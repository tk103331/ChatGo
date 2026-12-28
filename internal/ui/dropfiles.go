package ui

import (
	"fmt"
	"strings"

	mgo "github.com/egoist/mygo/ui"

	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

func (cw *ChatWindow) composerDrop(c *mgo.Context, element mgo.Element, draft *string, root string) {
	if files := element.DroppedFiles(); len(files) > 0 {
		cw.addDroppedFiles(files, draft, root)
	}
	if element.FileDragOver() {
		element.Border(mtheme.FocusWidth, mcore.Tokens(c).Focus).Background(mcore.Tokens(c).Selection)
	}
}

// addDroppedFiles turns files dropped on the composer into @-mentions, the
// same references the context picker inserts. Paths outside the workspace stay
// absolute so the agent can still find them.
func (cw *ChatWindow) addDroppedFiles(paths []string, draft *string, root string) {
	added := 0
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		rel := relativeToRoot(root, path)
		if rel == "" {
			continue
		}
		mention := "@" + rel + " "
		if strings.Contains(*draft, mention) {
			continue
		}
		appendMention(draft, rel)
		added++
	}
	if added > 0 {
		cw.toast(fmt.Sprintf("已添加 %d 个文件引用", added), mcore.SeveritySuccess)
	}
	cw.invalidate()
}
