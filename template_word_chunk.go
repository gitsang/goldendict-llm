package main

import (
	"bytes"
	_ "embed"
	"html/template"
)

//go:embed static/word-chunks.html.tmpl
var wordChunksTemplateString string

var wordChunksTemplate = template.Must(template.New("word-chunks.html.tmpl").Funcs(funcMap).Parse(wordChunksTemplateString))

// WordChunk is one self-contained JSON object in the streaming word protocol.
// A single struct carries every variant so the decoder stays allocation-simple.
type WordChunk struct {
	Type string

	Word            string
	Pronunciation   Pronunciation
	PartOfSpeech    string
	GrammaticalInfo string

	English  string
	Chinese  string
	Synonym  string
	Examples []Example

	Phrase string
	Style  string
}

type wordHeadView struct {
	AdapterName string
	Model       string

	Word            string
	Pronunciation   Pronunciation
	PartOfSpeech    string
	GrammaticalInfo string
}

type wordDefinitionView struct {
	Index      int
	Definition Definition
}

type wordIdiomView struct {
	Index int
	Idiom Idiom
}

type wordRelatedView struct {
	Word            string
	PartOfSpeech    string
	GrammaticalInfo string
}

// wordChunkRenderer numbers definitions and idioms as they arrive, because the
// full entry is never materialised during streaming.
type wordChunkRenderer struct {
	adapterName string
	model       string

	definitions    int
	idioms         int
	altDefinitions int
}

func newWordChunkRenderer(adapter AdapterConfig) *wordChunkRenderer {
	return &wordChunkRenderer{adapterName: adapter.Name, model: adapter.Model}
}

func (r *wordChunkRenderer) Render(chunk *WordChunk) (string, error) {
	name, data := r.view(chunk)
	if name == "" {
		return "", nil
	}
	var buf bytes.Buffer
	if err := wordChunksTemplate.ExecuteTemplate(&buf, name, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func (r *wordChunkRenderer) view(chunk *WordChunk) (string, any) {
	switch chunk.Type {
	case "head":
		return "head", wordHeadView{
			AdapterName:     r.adapterName,
			Model:           r.model,
			Word:            chunk.Word,
			Pronunciation:   chunk.Pronunciation,
			PartOfSpeech:    chunk.PartOfSpeech,
			GrammaticalInfo: chunk.GrammaticalInfo,
		}
	case "definition":
		r.definitions++
		return "definition", wordDefinitionView{
			Index: r.definitions,
			Definition: Definition{
				English:  chunk.English,
				Chinese:  chunk.Chinese,
				Synonym:  chunk.Synonym,
				Examples: chunk.Examples,
			},
		}
	case "idiom":
		r.idioms++
		return "idiom", wordIdiomView{
			Index: r.definitions + r.idioms,
			Idiom: Idiom{
				Phrase:   chunk.Phrase,
				Style:    chunk.Style,
				English:  chunk.English,
				Chinese:  chunk.Chinese,
				Examples: chunk.Examples,
			},
		}
	case "altHead":
		return "altHead", wordRelatedView{
			Word:            chunk.Word,
			PartOfSpeech:    chunk.PartOfSpeech,
			GrammaticalInfo: chunk.GrammaticalInfo,
		}
	case "altDefinition":
		r.altDefinitions++
		return "altDefinition", wordDefinitionView{
			Index: r.altDefinitions,
			Definition: Definition{
				English:  chunk.English,
				Chinese:  chunk.Chinese,
				Synonym:  chunk.Synonym,
				Examples: chunk.Examples,
			},
		}
	case "related":
		return "related", wordRelatedView{
			Word:            chunk.Word,
			PartOfSpeech:    chunk.PartOfSpeech,
			GrammaticalInfo: chunk.GrammaticalInfo,
		}
	default:
		return "", nil
	}
}
