package models

import "sort"

// VersionInfo reports the 1-based position of message id among its versions
// and the total number of versions. total <= 1 means there is no switcher.
func (c *Conversation) VersionInfo(id string) (index, total int) {
	if c == nil {
		return 0, 0
	}
	versions := c.Versions(id)
	for i, m := range versions {
		if m.ID == id {
			return i + 1, len(versions)
		}
	}
	return 0, len(versions)
}

// Versions returns every message sharing id's VersionGroup (including id),
// ordered oldest to newest. A message without a group has one version.
func (c *Conversation) Versions(id string) []Message {
	if c == nil {
		return nil
	}
	all := c.allMessages()
	target, ok := all[id]
	if !ok {
		return nil
	}
	if target.VersionGroup == "" {
		return []Message{target}
	}
	var out []Message
	for _, m := range all {
		if m.VersionGroup == target.VersionGroup {
			out = append(out, m)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Seq != out[j].Seq {
			return out[i].Seq < out[j].Seq
		}
		return out[i].Timestamp.Before(out[j].Timestamp)
	})
	return out
}

// NeighborVersion returns the version before (delta -1) or after (delta +1)
// of id, if any.
func (c *Conversation) NeighborVersion(id string, delta int) (Message, bool) {
	versions := c.Versions(id)
	for i, m := range versions {
		if m.ID != id {
			continue
		}
		next := i + delta
		if next < 0 || next >= len(versions) {
			return Message{}, false
		}
		return versions[next], true
	}
	return Message{}, false
}

func (c *Conversation) allMessages() map[string]Message {
	out := make(map[string]Message, len(c.Messages)+len(c.StashedMessages))
	for _, m := range c.StashedMessages {
		out[m.ID] = m
	}
	for _, m := range c.Messages {
		out[m.ID] = m
	}
	return out
}

// ensureActiveParents fills ParentID for legacy active-chain messages so
// branching can walk the tree.
func (c *Conversation) ensureActiveParents() {
	for i := range c.Messages {
		if i == 0 {
			continue
		}
		if c.Messages[i].ParentID == "" {
			c.Messages[i].ParentID = c.Messages[i-1].ID
		}
	}
}

// nextCloneID returns a new message ID based on oldID that is not used by
// any active or stashed message.
func (c *Conversation) nextCloneID(oldID string) string {
	used := c.allMessages()
	for {
		if c.NextSeq < 1 {
			c.NextSeq = 1
		}
		id := oldID + "~v" + itoa(c.NextSeq)
		c.NextSeq++
		if _, exists := used[id]; !exists {
			return id
		}
	}
}

func itoa(n int) string {
	if n <= 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// stashTurnsForIDs moves turns that reference any ID in ids from Turns into
// StashedTurns. remapUser optionally rewrites a user message ID on the
// stashed copy (used when an edited user message is cloned).
func (c *Conversation) stashTurnsForIDs(ids map[string]bool, remapUser map[string]string) {
	if len(ids) == 0 {
		return
	}
	kept := c.Turns[:0]
	for _, t := range c.Turns {
		if ids[t.ReplyMsgID] || ids[t.UserMsgID] {
			st := t
			if nid, ok := remapUser[st.UserMsgID]; ok {
				st.UserMsgID = nid
			}
			c.StashedTurns = append(c.StashedTurns, st)
			continue
		}
		kept = append(kept, t)
	}
	c.Turns = kept
}

// BranchRegenerate replaces the assistant reply at idx with replacement,
// stashing the old reply and any following messages as an alternate branch so
// the previous version can be restored from the UI.
func (c *Conversation) BranchRegenerate(idx int, replacement Message) bool {
	if c == nil || idx < 0 || idx >= len(c.Messages) {
		return false
	}
	c.ensureActiveParents()
	old := c.Messages[idx]
	group := old.VersionGroup
	if group == "" {
		group = "v_" + old.ID
	}
	old.VersionGroup = group
	stash := append([]Message(nil), c.Messages[idx:]...)
	stash[0] = old
	ids := make(map[string]bool, len(stash))
	for _, m := range stash {
		ids[m.ID] = true
	}
	c.stashTurnsForIDs(ids, nil)
	c.StashedMessages = append(c.StashedMessages, stash...)
	replacement.ParentID = old.ParentID
	replacement.VersionGroup = group
	if replacement.Seq == 0 {
		c.AssignSeq(&replacement)
	}
	c.Messages = append(c.Messages[:idx], replacement)
	return true
}

// BranchEdit edits the user message at idx in place (keeping its ID, as the
// existing API expects) while stashing the previous wording and its following
// messages as an alternate branch.
func (c *Conversation) BranchEdit(idx int, newContent string) bool {
	if c == nil || idx < 0 || idx >= len(c.Messages) {
		return false
	}
	c.ensureActiveParents()
	old := c.Messages[idx]
	group := old.VersionGroup
	if group == "" {
		group = "v_" + old.ID
	}
	// Clone the previous version of the edited message (and its suffix) so
	// the active message can keep the original ID.
	stash := make([]Message, 0, len(c.Messages)-idx)
	cloneHead := old
	if old.Source != nil {
		cp := *old.Source
		cloneHead.Source = &cp
	}
	cloneHead.ID = c.nextCloneID(old.ID)
	cloneHead.VersionGroup = group
	cloneHead.OptimisticID = ""
	c.AssignSeq(&cloneHead)
	stash = append(stash, cloneHead)
	ids := map[string]bool{cloneHead.ID: true, old.ID: true}
	for _, m := range c.Messages[idx+1:] {
		cp := m
		if cp.ParentID == old.ID || cp.ParentID == "" {
			cp.ParentID = cloneHead.ID
		}
		stash = append(stash, cp)
		ids[cp.ID] = true
	}
	c.stashTurnsForIDs(ids, map[string]string{old.ID: cloneHead.ID})
	c.StashedMessages = append(c.StashedMessages, stash...)

	active := old
	active.Content = newContent
	active.VersionGroup = group
	active.Streaming = false
	active.Stopped = false
	active.ReplyError = ""
	active.SnapshotID = ""
	active.Reasoning = ""
	active.Segments = nil
	active.ToolCalls = nil
	active.A2UI = nil
	c.AssignSeq(&active)
	c.Messages = append(c.Messages[:idx], active)
	return true
}

// SwitchVersion makes the branch containing targetID the active path,
// preferring the target's newest descendant chain.
func (c *Conversation) SwitchVersion(targetID string) bool {
	if c == nil {
		return false
	}
	c.ensureActiveParents()
	all := c.allMessages()
	target, ok := all[targetID]
	if !ok || target.VersionGroup == "" {
		return false
	}
	children := map[string][]Message{}
	for _, m := range all {
		if m.ParentID != "" {
			if _, exists := all[m.ParentID]; exists {
				children[m.ParentID] = append(children[m.ParentID], m)
			}
		}
	}
	for parent := range children {
		list := children[parent]
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].Seq != list[j].Seq {
				return list[i].Seq < list[j].Seq
			}
			return list[i].Timestamp.Before(list[j].Timestamp)
		})
		children[parent] = list
	}
	// Ancestors from target to root, reversed.
	var path []Message
	seen := map[string]bool{}
	cur := target
	for {
		if seen[cur.ID] {
			break
		}
		seen[cur.ID] = true
		path = append(path, cur)
		if cur.ParentID == "" {
			break
		}
		p, ok := all[cur.ParentID]
		if !ok {
			break
		}
		cur = p
	}
	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}
	// Descendants: follow the newest child until a leaf.
	last := path[len(path)-1]
	for {
		cs := children[last.ID]
		if len(cs) == 0 {
			break
		}
		next := cs[len(cs)-1]
		if seen[next.ID] {
			break
		}
		seen[next.ID] = true
		path = append(path, next)
		last = next
	}
	pathIDs := make(map[string]bool, len(path))
	for _, m := range path {
		pathIDs[m.ID] = true
	}
	// Stash everything else in stable Seq order.
	var stash []Message
	for _, m := range all {
		if !pathIDs[m.ID] {
			stash = append(stash, m)
		}
	}
	sort.SliceStable(stash, func(i, j int) bool { return stash[i].Seq < stash[j].Seq })

	// Restore turns that belong to the new active path and stash the rest.
	seenTurns := map[string]bool{}
	var candidates []Turn
	for _, t := range append(append([]Turn(nil), c.Turns...), c.StashedTurns...) {
		if seenTurns[t.ID] {
			continue
		}
		seenTurns[t.ID] = true
		candidates = append(candidates, t)
	}
	idxOf := make(map[string]int, len(path))
	for i, m := range path {
		idxOf[m.ID] = i
	}
	var activeTurns, stashTurns []Turn
	sort.SliceStable(candidates, func(i, j int) bool {
		return idxOf[candidates[i].UserMsgID] < idxOf[candidates[j].UserMsgID]
	})
	for _, t := range candidates {
		if pathIDs[t.UserMsgID] && pathIDs[t.ReplyMsgID] {
			activeTurns = append(activeTurns, t)
		} else {
			stashTurns = append(stashTurns, t)
		}
	}

	c.Messages = path
	c.StashedMessages = stash
	c.Turns = activeTurns
	c.StashedTurns = stashTurns
	return true
}

// BranchConversation creates a new conversation copying src up to and
// including message index upto. The branch keeps the provider/agent/workspace
// settings and links back through ParentID.
func (cm *ConversationManager) BranchConversation(src *Conversation, upto int, title string) (*Conversation, error) {
	if src == nil {
		return nil, nil
	}
	if upto < 0 || upto >= len(src.Messages) {
		upto = len(src.Messages) - 1
	}
	if upto < 0 {
		upto = -1
	}
	conv, err := cm.CreateConversation(title, src.Provider, src.Model)
	if err != nil {
		return nil, err
	}
	conv.Workspace = src.Workspace
	conv.Agent = src.Agent
	conv.ACPMode = src.ACPMode
	conv.ACPConfig = src.ACPConfig
	conv.Provider = src.Provider
	conv.Model = src.Model
	conv.Skills = append([]string(nil), src.Skills...)
	conv.Tools = append([]string(nil), src.Tools...)
	conv.ToolsSet = src.ToolsSet
	conv.ParentID = src.ID
	if upto >= 0 {
		cp := append([]Message(nil), src.Messages[:upto+1]...)
		for i := range cp {
			cp[i].Streaming = false
		}
		conv.Messages = cp
		alive := make(map[string]bool, len(cp))
		for _, m := range cp {
			alive[m.ID] = true
		}
		for _, t := range src.Turns {
			if alive[t.UserMsgID] && alive[t.ReplyMsgID] {
				conv.Turns = append(conv.Turns, t)
			}
		}
	}
	if err := cm.SaveConversation(conv); err != nil {
		return nil, err
	}
	return conv, nil
}
