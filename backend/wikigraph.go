package main

import (
	"database/sql"
	"encoding/json"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// The wiki's graph view: every article as a node and every connection
// between two articles as an edge. Connections come from two places, kept
// apart so the page can show either: what the story itself says (the infobox
// links and related lists, from loadSourceFacts — the same ones the article
// pages show) and the [[links]] people wrote in the wiki text.

type graphNode struct {
	Type    string `json:"type"`
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Picture string `json:"picture"`
	Written bool   `json:"written"`
}

// graphEdge joins two nodes, named "type:id". The pair is unordered; Story
// and Link say where the connection comes from (both can be true).
type graphEdge struct {
	A     string `json:"a"`
	B     string `json:"b"`
	Story bool   `json:"story"`
	Link  bool   `json:"link"`
}

type graphPayload struct {
	Nodes []graphNode `json:"nodes"`
	Edges []graphEdge `json:"edges"`
	// Merged maps a node that was folded into another to the one it is now
	// part of: a kingdom's faction ("faction:3") to the kingdom ("location:1").
	Merged map[string]string `json:"merged"`
}

func refKey(typ string, id int64) string { return typ + ":" + strconv.FormatInt(id, 10) }

// wikiTexts gathers every text of the wiki that can hold a link (has a "[["),
// per entry, and which article ("type:id") each entry belongs to.
func wikiTexts(db *sql.DB) (texts map[int64][]string, owner map[int64]string) {
	texts = map[int64][]string{}
	owner = map[int64]string{}
	rows, err := db.Query(`SELECT id, entity_type, entity_id, summary, fields FROM wiki_entries`)
	if err != nil {
		return
	}
	for rows.Next() {
		var eid, ent int64
		var et, summary, fields string
		if rows.Scan(&eid, &et, &ent, &summary, &fields) != nil {
			continue
		}
		owner[eid] = refKey(et, ent)
		if strings.Contains(summary, "[[") {
			texts[eid] = append(texts[eid], summary)
		}
		var m map[string]string
		if strings.Contains(fields, "[[") && json.Unmarshal([]byte(fields), &m) == nil {
			for _, v := range m {
				texts[eid] = append(texts[eid], v)
			}
		}
	}
	if err := rows.Err(); err != nil {
		noteReadError("wikiTexts", err)
	}
	rows.Close()
	for _, q := range []string{
		`SELECT entry_id, title || char(10) || body FROM wiki_sections WHERE instr(title, '[[') OR instr(body, '[[')`,
		`SELECT entry_id, value FROM wiki_infobox WHERE instr(value, '[[')`,
	} {
		rows, err := db.Query(q)
		if err != nil {
			continue
		}
		for rows.Next() {
			var eid int64
			var s string
			if rows.Scan(&eid, &s) == nil {
				texts[eid] = append(texts[eid], s)
			}
		}
		if err := rows.Err(); err != nil {
			noteReadError("wikiTexts", err)
		}
		rows.Close()
	}
	return
}

func buildWikiGraph(db *sql.DB) (*graphPayload, error) {
	items, err := listWikiItems(db)
	if err != nil {
		return nil, err
	}
	out := &graphPayload{Nodes: []graphNode{}, Edges: []graphEdge{}, Merged: map[string]string{}}
	// A kingdom's faction (kingdoms.go) is the kingdom on the graph: one node,
	// with the connections of both.
	if rows, err := db.Query(`SELECT id, kingdom_id FROM factions WHERE kingdom_id IS NOT NULL`); err == nil {
		for rows.Next() {
			var f, k int64
			if rows.Scan(&f, &k) == nil {
				out.Merged[refKey("faction", f)] = refKey("location", k)
			}
		}
		if err := rows.Err(); err != nil {
			noteReadError("buildWikiGraph", err)
		}
		rows.Close()
	}
	exists := map[string]bool{}
	for _, it := range items {
		exists[refKey(it.Type, it.ID)] = true
	}
	for k, into := range out.Merged {
		if !exists[into] {
			delete(out.Merged, k)
		}
	}
	for _, it := range items {
		if _, folded := out.Merged[refKey(it.Type, it.ID)]; folded {
			continue
		}
		out.Nodes = append(out.Nodes, graphNode{Type: it.Type, ID: it.ID, Name: it.Name, Picture: it.Picture, Written: it.Written})
	}

	edges := map[[2]string]*graphEdge{}
	add := func(a, b string, story bool) {
		if into, ok := out.Merged[a]; ok {
			a = into
		}
		if into, ok := out.Merged[b]; ok {
			b = into
		}
		if a == b || !exists[a] || !exists[b] {
			return
		}
		if b < a {
			a, b = b, a
		}
		e := edges[[2]string{a, b}]
		if e == nil {
			e = &graphEdge{A: a, B: b}
			edges[[2]string{a, b}] = e
		}
		if story {
			e.Story = true
		} else {
			e.Link = true
		}
	}

	// What the story connects: each article's facts, as its page shows them.
	// That is a few queries per article, so several workers read them at
	// once (only reads; the edges are added afterwards, in order).
	areas := readMapAreas(db)
	linked := make([][]string, len(items))
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(8, runtime.NumCPU()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				it := items[i]
				a := &wikiArticle{Type: it.Type, ID: it.ID, allRelations: true, areas: areas, linksOnly: true}
				loadSourceFacts(db, a)
				for _, f := range a.Facts {
					if f.Link != nil {
						linked[i] = append(linked[i], refKey(f.Link.Type, f.Link.ID))
					}
				}
				for _, g := range a.Groups {
					for _, r := range g.Items {
						linked[i] = append(linked[i], refKey(r.Type, r.ID))
					}
				}
			}
		}()
	}
	for i := range items {
		next <- i
	}
	close(next)
	wg.Wait()
	for i, it := range items {
		from := refKey(it.Type, it.ID)
		for _, to := range linked[i] {
			add(from, to, true)
		}
	}

	// What the wiki text links.
	index := newWikiLinkIndex(items)
	texts, owner := wikiTexts(db)
	for eid, parts := range texts {
		from := owner[eid]
		for _, p := range parts {
			for _, m := range findWikiLinks(p) {
				if ref := index.resolve(m.Target); ref != nil {
					add(from, refKey(ref.Type, ref.ID), false)
				}
			}
		}
	}

	for _, e := range edges {
		out.Edges = append(out.Edges, *e)
	}
	sort.Slice(out.Edges, func(i, j int) bool {
		if out.Edges[i].A != out.Edges[j].A {
			return out.Edges[i].A < out.Edges[j].A
		}
		return out.Edges[i].B < out.Edges[j].B
	})
	return out, nil
}
