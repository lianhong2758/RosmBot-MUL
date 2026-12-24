package chatgpt

import (
	"unicode/utf8"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

var markdown = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.TaskList))

func needsDrawing(reply string) bool {
	if utf8.RuneCountInString(reply) > 200 {
		return true
	}
	doc := markdown.Parser().Parse(text.NewReader([]byte(reply)))
	for block := doc.FirstChild(); block != nil; block = block.NextSibling() {
		if block.Kind() != ast.KindParagraph {
			return true
		}
		for child := block.FirstChild(); child != nil; child = child.NextSibling() {
			if child.Kind() != ast.KindText {
				return true
			}
		}
	}
	return false
}

func sendAnswer(ctx *rosm.Ctx, reply, usage string) {
	if needsDrawing(reply) && ctx.SendMarkdownImage(reply+"\n\n---\n\n"+usage, message.Reply()) {
		return
	}
	ctx.Send(message.Reply(), message.Text(reply, "\n", usage))
}
