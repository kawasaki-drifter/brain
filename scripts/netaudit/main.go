// netaudit is the structural half of phase-4 round 2's fix 3: a go/packages + go/types audit of
// every call reachable from a given package pattern (scoped here to internal/door/video and
// whatever it imports from brain, per the brief) that could open an outbound network connection
// or write to one. It resolves each call by TYPE, not by source text, so renaming an import, dot-
// importing a package, or wrapping a *net.UDPConn in a differently-named local type does not hide
// a dial or a write the way a grep-based script (scripts/gate-prd3.sh) can be dodged — the review
// brief's mutant D7 (a goroutine that net.Dial's the RTSP host directly and hand-assembles an
// ANNOUNCE-shaped request one byte at a time, never calling exec.Command/BuildFFmpegArgs or any
// forbidden literal token) is exactly the shape this program exists to catch: net.Dial is a
// direct, named stdlib call no matter what local variable or goroutine wraps it.
//
// Flagged, unless the call's own source line carries an explicit "<tag>-allow:" comment:
//   - a direct call to a known network-dial function/method (net.Dial*, (*net.Dialer).Dial*,
//     tls.Dial*, net/http's Get/Post/Head/PostForm/(*Client).Do etc.)
//   - os/exec.Command/CommandContext (always allow-listed explicitly, never inferred safe by
//     argument content — ffmpeg's own invocation in door.go carries the marker)
//   - a call to any Write*-named method whose receiver's STATIC type implements net.Conn or
//     net.PacketConn (resolved via go/types.Implements against the real interface types loaded
//     from package "net", not by the receiver's declared name)
//
// Usage: go run ./scripts/netaudit <package-pattern> [more patterns...]
package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"regexp"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

// denyFuncs is keyed by the call's fully-qualified name: "<import-path>.<Func>" for a
// package-level function, "(<receiver-type>).<Method>" for a method — see qualifiedName.
var denyFuncs = map[string]string{
	"net.Dial":                    "opens an outbound network connection",
	"net.DialTCP":                 "opens an outbound TCP connection",
	"net.DialUDP":                 "opens an outbound UDP connection",
	"net.DialIP":                  "opens an outbound IP connection",
	"net.DialUnix":                "opens a unix socket connection",
	"net.DialTimeout":             "opens an outbound network connection",
	"(*net.Dialer).Dial":          "opens an outbound network connection",
	"(*net.Dialer).DialContext":   "opens an outbound network connection",
	"crypto/tls.Dial":             "opens an outbound TLS connection",
	"crypto/tls.DialWithDialer":   "opens an outbound TLS connection",
	"net/http.Get":                "makes an outbound HTTP request",
	"net/http.Post":               "makes an outbound HTTP request",
	"net/http.Head":               "makes an outbound HTTP request",
	"net/http.PostForm":           "makes an outbound HTTP request",
	"(*net/http.Client).Do":       "makes an outbound HTTP request",
	"(*net/http.Client).Get":      "makes an outbound HTTP request",
	"(*net/http.Client).Post":     "makes an outbound HTTP request",
	"(*net/http.Client).Head":     "makes an outbound HTTP request",
	"(*net/http.Client).PostForm": "makes an outbound HTTP request",
	"os/exec.Command":             "spawns a subprocess — must be allow-listed explicitly, never inferred safe by its argument text",
	"os/exec.CommandContext":      "spawns a subprocess — must be allow-listed explicitly, never inferred safe by its argument text",
}

var writeMethodRE = regexp.MustCompile(`^Write`)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: netaudit <package-pattern> [more patterns...]")
		os.Exit(2)
	}

	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles |
			packages.NeedImports | packages.NeedDeps | packages.NeedTypes |
			packages.NeedSyntax | packages.NeedTypesInfo,
	}
	pkgs, err := packages.Load(cfg, os.Args[1:]...)
	if err != nil {
		fmt.Fprintln(os.Stderr, "netaudit: load:", err)
		os.Exit(1)
	}
	if packages.PrintErrors(pkgs) > 0 {
		os.Exit(1)
	}

	// net.Conn/net.PacketConn are only resolvable if package "net" is actually loaded — true for
	// any pattern set that includes a door, but not for a pattern scoped to a package with no net
	// import at all (e.g. cmd/rfdetr on its own, per gate-prd3.sh's own PRODUCT_DIRS treating it as
	// product code with no net surface). That is not an audit failure: flagCall's direct-call
	// checks (net.Dial, exec.Command, etc.) don't need these interfaces at all, and
	// implementsEither already treats a nil interface as "skip this check" — so a nil netConn/
	// netPacketConn here just means the Write-on-net.Conn heuristic can't fire for this pattern
	// set, which is correct: nothing in it could implement net.Conn if net.Conn was never loaded.
	netConn, netPacketConn := findNetInterfaces(pkgs)

	var findings []string
	visited := map[string]bool{}
	packages.Visit(pkgs, func(p *packages.Package) bool {
		if !strings.HasPrefix(p.PkgPath, "brain/") || visited[p.PkgPath] {
			return true
		}
		visited[p.PkgPath] = true
		findings = append(findings, auditPackage(p, netConn, netPacketConn)...)
		return true
	}, nil)

	sort.Strings(findings)
	if len(findings) > 0 {
		fmt.Fprintln(os.Stderr, "netaudit: FAIL — outbound-network-capable call(s) with no allow-list marker:")
		for _, f := range findings {
			fmt.Fprintln(os.Stderr, " ", f)
		}
		os.Exit(1)
	}
	fmt.Println("netaudit: PASS — no un-allow-listed outbound-network-capable call in scope")
}

func findNetInterfaces(pkgs []*packages.Package) (netConn, netPacketConn *types.Interface) {
	packages.Visit(pkgs, func(p *packages.Package) bool {
		if p.PkgPath != "net" || p.Types == nil {
			return true
		}
		if o := p.Types.Scope().Lookup("Conn"); o != nil {
			netConn, _ = o.Type().Underlying().(*types.Interface)
		}
		if o := p.Types.Scope().Lookup("PacketConn"); o != nil {
			netPacketConn, _ = o.Type().Underlying().(*types.Interface)
		}
		return true
	}, nil)
	return netConn, netPacketConn
}

func auditPackage(p *packages.Package, netConn, netPacketConn *types.Interface) []string {
	var out []string
	for i, file := range p.Syntax {
		fname := ""
		if i < len(p.CompiledGoFiles) {
			fname = p.CompiledGoFiles[i]
		}
		if strings.HasSuffix(fname, "_test.go") {
			continue // test-only code is not product code; out of this audit's scope
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if reason, label := flagCall(p, call, netConn, netPacketConn); reason != "" {
				if lineAllowListed(p, call.Pos()) {
					return true
				}
				pos := p.Fset.Position(call.Pos())
				out = append(out, fmt.Sprintf("%s: %s — %s", pos, label, reason))
			}
			return true
		})
	}
	return out
}

// flagCall returns a non-empty reason when call matches a denied shape: either a direct call to
// a denyFuncs entry, or a Write*-named method whose receiver's static type implements net.Conn or
// net.PacketConn.
func flagCall(p *packages.Package, call *ast.CallExpr, netConn, netPacketConn *types.Interface) (reason, label string) {
	if fn := calleeFunc(p.TypesInfo, call); fn != nil {
		name := qualifiedName(fn)
		if r, ok := denyFuncs[name]; ok {
			return r, name
		}
	}

	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || !writeMethodRE.MatchString(sel.Sel.Name) {
		return "", ""
	}
	// sel.X may itself be a package qualifier (e.g. "os" in os.WriteFile) rather than a value —
	// that shape is a plain function call already handled (or not) by the denyFuncs map above,
	// never a method call on a net.Conn-implementing receiver.
	if xIdent, ok := sel.X.(*ast.Ident); ok {
		if _, isPkgName := p.TypesInfo.Uses[xIdent].(*types.PkgName); isPkgName {
			return "", ""
		}
	}
	recvType := p.TypesInfo.TypeOf(sel.X)
	if recvType == nil {
		return "", ""
	}
	if implementsEither(recvType, netConn, netPacketConn) {
		return "writes to a net.Conn/net.PacketConn-implementing value", "*." + sel.Sel.Name + "(...)"
	}
	return "", ""
}

func implementsEither(t types.Type, ifaces ...*types.Interface) bool {
	for _, iface := range ifaces {
		if iface == nil {
			continue
		}
		if types.Implements(t, iface) {
			return true
		}
		// A value receiver's addressable pointer form often carries the interface's method set
		// (e.g. *net.UDPConn implements net.Conn while a bare net.UDPConn value does not quite
		// line up the same way call sites are typed) — check both forms, since the audit must not
		// miss a wrapped/aliased pointer type just because the AST expression's static type came
		// back as the pointee.
		if ptr := types.NewPointer(t); types.Implements(ptr, iface) {
			return true
		}
	}
	return false
}

func calleeFunc(info *types.Info, call *ast.CallExpr) *types.Func {
	var ident *ast.Ident
	switch f := call.Fun.(type) {
	case *ast.Ident:
		ident = f
	case *ast.SelectorExpr:
		ident = f.Sel
	default:
		return nil
	}
	fn, _ := info.Uses[ident].(*types.Func)
	return fn
}

// qualifiedName renders fn as "<import-path>.<Func>" for a package-level function, or
// "(<receiver-type>).<Method>" for a method — matching denyFuncs's keys. Built from fn.Pkg().Path()
// directly (never from a Type.String() default rendering), so it is stable regardless of any
// local import alias or dot-import at the call site.
func qualifiedName(fn *types.Func) string {
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return ""
	}
	if recv := sig.Recv(); recv != nil {
		return fmt.Sprintf("(%s).%s", recvTypeName(recv.Type()), fn.Name())
	}
	if fn.Pkg() == nil {
		return fn.Name()
	}
	return fn.Pkg().Path() + "." + fn.Name()
}

// recvTypeName renders a (possibly pointer) named receiver type as "*<pkgpath>.<Name>" /
// "<pkgpath>.<Name>", the same shape denyFuncs's method keys use.
func recvTypeName(t types.Type) string {
	star := ""
	if p, ok := t.(*types.Pointer); ok {
		star = "*"
		t = p.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok {
		return star + t.String()
	}
	obj := named.Obj()
	if obj.Pkg() == nil {
		return star + obj.Name()
	}
	return star + obj.Pkg().Path() + "." + obj.Name()
}

// lineAllowListed reports whether the source line containing pos carries a "<tag>-allow:" marker
// comment — the one, explicit, human-reviewed way to tell this audit a call is intentional
// (the existing receive-only listeners and counted wrappers already carry "gate-prd1-allow:" for
// scripts/gate-prd1.sh's own grep audit; this program recognizes that same marker rather than
// inventing a second convention, plus "netaudit-allow:" for sites this audit alone needs to clear,
// such as the one legitimate exec.Command call in internal/door/video).
func lineAllowListed(p *packages.Package, pos token.Pos) bool {
	position := p.Fset.Position(pos)
	for _, f := range p.Syntax {
		if p.Fset.Position(f.Pos()).Filename != position.Filename {
			continue
		}
		for _, cg := range f.Comments {
			for _, c := range cg.List {
				cpos := p.Fset.Position(c.Pos())
				if cpos.Filename == position.Filename && cpos.Line == position.Line &&
					(strings.Contains(c.Text, "-allow:")) {
					return true
				}
			}
		}
	}
	return false
}
