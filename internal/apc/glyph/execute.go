// Ported from Ghostty src/terminal/apc/glyph/execute.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package glyph

// Execute runs a request. The response is nil if there is none.
func Execute(g *Glossary, r Request) Response {
	switch r := r.(type) {
	case Support:
		return SupportResponse{Glyf: true}
	case Query:
		cp, ok := r.Codepoint()
		if !ok {
			return nil
		}
		_, covered := g.Get(cp)
		return QueryResponse{cp, Coverage{Glossary: covered}}
	case Register:
		return register(g, r)
	case Clear:
		return clearGlyphs(g, r)
	}
	return nil
}

func register(g *Glossary, r Register) Response {
	cp, ok := r.Codepoint()
	err := ErrMalformedPayload
	if ok {
		var e Entry
		if e, err = NewEntry(r); err == nil {
			err = g.Register(cp, e)
		}
	}
	reply := r.Reply()
	if err == nil {
		if reply != ReplyAll {
			return nil
		}
		return RegisterResponse{Codepoint: cp}
	}
	if reply == ReplyNone {
		return nil
	}
	if !ok {
		cp = 0
	}
	reason := ReasonMalformedPayload
	switch err {
	case ErrOutOfNamespace:
		reason = ReasonOutOfNamespace
	case ErrPayloadTooLarge:
		reason = ReasonPayloadTooLarge
	case ErrCompositeUnsupported:
		reason = ReasonCompositeUnsupported
	case ErrHintingUnsupported:
		reason = ReasonHintingUnsupported
	}
	return RegisterResponse{cp, StatusError, reason}
}

func clearGlyphs(g *Glossary, c Clear) Response {
	cp, ok := c.Codepoint()
	switch {
	case ok:
		if g.Delete(cp) != nil {
			return ClearResponse{StatusError, ReasonOutOfNamespace}
		}
	case c.HasCodepoint():
		return ClearResponse{StatusError, ReasonMalformedPayload}
	default:
		g.Clear()
	}
	return ClearResponse{}
}
