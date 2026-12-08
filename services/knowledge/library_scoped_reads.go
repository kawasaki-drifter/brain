package knowledge

import (
	"context"
	"database/sql"
	"fmt"
)

// DocQuery is a bounded, (loc_start, id)-ordered read of ONE document's chunks — the library's
// scoped read (`GET /v1/library?doc_id=`, docs/07-APP-API.md §8 rev 2, `24LIB-P1`). Unlike Retrieve
// it is never a MaxLimit-capped SAMPLE of the whole corpus: `WHERE doc_id = ?` makes every one of the
// named document's rows reachable regardless of where its id sorts among the corpus's other
// documents — the defect this unit exists to catch (`gates/library-scoped-reads` CONTRACT §2).
type DocQuery struct {
	DocID string
	Limit int // REQUIRED > 0; capped at MaxLimit, same as RetrieveQuery.TopK.
	// HasAfter/AfterLocStart/AfterID carry the last row of the previous page (exclusive), ascending
	// (loc_start, id) — the wire cursor `&after=<loc_start>,<id>`.
	HasAfter      bool
	AfterLocStart int
	AfterID       string
}

// RetrieveDoc reads one document's chunks. See DocQuery.
func (s *Store) RetrieveDoc(ctx context.Context, q DocQuery) ([]Chunk, error) {
	out, err := s.retrieveDoc(ctx, q)
	return out, withheldEngineWords(roleCorpus, err)
}

func (s *Store) retrieveDoc(ctx context.Context, q DocQuery) ([]Chunk, error) {
	if q.DocID == "" {
		return nil, fmt.Errorf("knowledge: RetrieveDoc needs a non-empty DocID")
	}
	if q.Limit <= 0 {
		return nil, fmt.Errorf("knowledge: RetrieveDoc needs Limit > 0; got %d", q.Limit)
	}
	if q.Limit > MaxLimit {
		q.Limit = MaxLimit
	}
	// Same custody seam retrieveCorpus takes before touching corpus_chunk — see its comment.
	if err := s.takeCorpusInventoryCustodyAtRead(ctx); err != nil {
		return nil, err
	}

	// L2.7 (gates/L2.7/CONTRACT.md §3): classification is appended only when THIS file's corpus_chunk
	// carries the column — a fixture that raw-SQL-seeded the older shape (gates/L3.8's own harness
	// predates it) is queried for exactly the columns it has. See store.go's classCol.
	selectCols := `c.id, c.doc_id, c.text, c.retrieval_text, c.provenance, c.injection_tag,
	        c.loc_start, c.loc_end, c.loc_page, c.parent_id,
	        coalesce(p.text, ''), coalesce(p.loc_start, 0), coalesce(p.loc_end, 0),
	        c.ingest_id, c.ingest_time
	   FROM corpus_chunk c
	   LEFT JOIN corpus_parent p ON p.id = c.parent_id`
	if s.classCol {
		selectCols = `c.id, c.doc_id, c.text, c.retrieval_text, c.provenance, c.injection_tag,
	        c.loc_start, c.loc_end, c.loc_page, c.parent_id,
	        coalesce(p.text, ''), coalesce(p.loc_start, 0), coalesce(p.loc_end, 0),
	        c.ingest_id, c.ingest_time, c.classification
	   FROM corpus_chunk c
	   LEFT JOIN corpus_parent p ON p.id = c.parent_id`
	}

	var (
		rows *sql.Rows
		err  error
	)
	if q.HasAfter {
		rows, err = s.db.QueryContext(ctx,
			`SELECT `+selectCols+`
			  WHERE c.doc_id = ? AND c.provenance <> ''
			    AND (c.loc_start > ? OR (c.loc_start = ? AND c.id > ?))
			  ORDER BY c.loc_start, c.id LIMIT ?`,
			q.DocID, q.AfterLocStart, q.AfterLocStart, q.AfterID, q.Limit)
	} else {
		rows, err = s.db.QueryContext(ctx,
			`SELECT `+selectCols+`
			  WHERE c.doc_id = ? AND c.provenance <> ''
			  ORDER BY c.loc_start, c.id LIMIT ?`,
			q.DocID, q.Limit)
	}
	if err != nil {
		return nil, fmt.Errorf("knowledge: retrieve doc: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []Chunk
	for rows.Next() {
		var c Chunk
		// intCell, not *int: see store.go's class-rule comment on the Locator scan destinations this
		// mirrors exactly — a stored cell never reaches a type database/sql will compose into an error.
		var start, end, page, parentStart, parentEnd intCell
		dest := []any{&c.ID, &c.DocID, &c.Text, &c.RetrievalText, &c.Provenance, &c.InjectionTag,
			&start, &end, &page, &c.ParentID, &c.ParentText, &parentStart, &parentEnd,
			&c.IngestID, &c.IngestTime}
		if s.classCol {
			dest = append(dest, &c.Classification)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, fmt.Errorf("knowledge: retrieve doc scan: %w", err)
		}
		c.Locator.Start, c.Locator.End, c.Locator.Page = int(start), int(end), int(page)
		c.ParentLocator.Start, c.ParentLocator.End = int(parentStart), int(parentEnd)
		if c.Provenance == "" {
			// Unreachable given the SQL filter; kept explicit for the same reason retrieveCorpus keeps it.
			continue
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// No per-row chunkSources enrichment here (unlike retrieveCorpus): the library row this query
	// serves (libraryRowOf, cmd/scd/main.go) never reads Chunk.Sources, and issuing one extra query
	// per row would turn a thousand-row page into a thousand round trips for a field nobody reads.
	return out, nil
}

// RetrieveWholeDocument reads EVERY chunk of one document, uncapped (`gates/summarise/CONTRACT.md` §0
// exception 2, `24SUMM-P1`/`D-49` bind 2) — it loops RetrieveDoc internally, paging past MaxLimit via
// the same (loc_start, id) cursor DocQuery already carries, until a page returns fewer than MaxLimit
// rows. The same pagination `24LIB-P1` already fixed for the bare `GET /v1/library?doc_id=` read,
// applied a second time at the SUMMARISE path's own entry point: a whole-document read that silently
// stopped at MaxLimit would be a SAMPLE, not the document.
func (s *Store) RetrieveWholeDocument(ctx context.Context, docID string) ([]Chunk, error) {
	var out []Chunk
	q := DocQuery{DocID: docID, Limit: MaxLimit}
	for {
		page, err := s.RetrieveDoc(ctx, q)
		if err != nil {
			return nil, err
		}
		out = append(out, page...)
		if len(page) < MaxLimit {
			return out, nil
		}
		last := page[len(page)-1]
		q = DocQuery{DocID: docID, Limit: MaxLimit, HasAfter: true, AfterLocStart: last.Locator.Start, AfterID: last.ID}
	}
}

// DocSummary is one row of the library's document view (`GET /v1/library?view=documents`, LSR-2):
// a document's identity and its TRUE total chunk count.
type DocSummary struct {
	DocID  string
	Chunks int
	// Classification is the document's L2.7 mark (gates/L2.7/CONTRACT.md §4/§6) — one value per
	// document, so any one of its chunks' marks answers for the whole document; MAX() in the aggregate
	// below is just a one-row-per-group picker here, not a Scheme-ranked derivation (that derivation,
	// C3's Max, is L3.6's export banner, not this view). "" when classCol is false.
	Classification string
}

// DocumentSummaries aggregates the corpus by document, ascending by DocID, with Chunks counted by a
// true `COUNT(*) ... GROUP BY doc_id` rather than counted off a MaxLimit-bounded Retrieve result —
// the latter undercounts any document whose chunks do not all fit under the cap (`24LIB-P1`).
// Bounded at MaxLimit DOCUMENTS (not MaxLimit chunks): paging past that many distinct documents is a
// named residual (`gates/library-scoped-reads/CONTRACT.md` §5 residual 1), not exercised by any corpus
// observed on this box (70 documents measured 2026-10-11, three orders of magnitude under the cap).
func (s *Store) DocumentSummaries(ctx context.Context) ([]DocSummary, error) {
	out, err := s.documentSummaries(ctx)
	return out, withheldEngineWords(roleCorpus, err)
}

func (s *Store) documentSummaries(ctx context.Context) ([]DocSummary, error) {
	if err := s.takeCorpusInventoryCustodyAtRead(ctx); err != nil {
		return nil, err
	}
	classSelect := ""
	if s.classCol {
		classSelect = ", MAX(classification)"
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT doc_id, COUNT(*)`+classSelect+` FROM corpus_chunk WHERE provenance <> '' GROUP BY doc_id ORDER BY doc_id LIMIT ?`,
		MaxLimit)
	if err != nil {
		return nil, fmt.Errorf("knowledge: document summaries: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []DocSummary
	for rows.Next() {
		var d DocSummary
		var count intCell
		dest := []any{&d.DocID, &count}
		if s.classCol {
			dest = append(dest, &d.Classification)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, fmt.Errorf("knowledge: document summaries scan: %w", err)
		}
		d.Chunks = int(count)
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
