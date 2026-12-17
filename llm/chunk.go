package llm

import "github.com/null3yte/subloom"

// ChunkDocument splits non-comment cues of doc into chunks of at most chunkSize cues.
// Cue IDs are assigned as 1-based positions in doc.Cues so operations map back
// deterministically even when subtitle indices are missing or duplicated.
func ChunkDocument(doc *subloom.Document, chunkSize int) ([]Chunk, error) {
	if doc == nil {
		return nil, ErrNilDocument
	}
	if chunkSize <= 0 {
		return nil, ErrInvalidChunkSize
	}

	var chunks []Chunk
	current := make([]ChunkCue, 0, min(chunkSize, len(doc.Cues)))

	for cuePos := range doc.Cues {
		cue := &doc.Cues[cuePos]
		if cue.Comment {
			continue
		}

		lines := collectEditableLines(cue)
		if len(lines) == 0 {
			continue
		}

		current = append(current, ChunkCue{
			ID:     cuePos + 1,
			Index:  cue.Index,
			Timing: cue.Timing,
			Lines:  lines,
		})

		if len(current) == chunkSize {
			chunks = append(chunks, Chunk{
				Index:  len(chunks),
				Format: doc.Format,
				Cues:   current,
			})
			current = make([]ChunkCue, 0, chunkSize)
		}
	}

	if len(current) > 0 {
		chunks = append(chunks, Chunk{
			Index:  len(chunks),
			Format: doc.Format,
			Cues:   current,
		})
	}

	return chunks, nil
}

func collectEditableLines(cue *subloom.Cue) []ChunkLine {
	var lines []ChunkLine
	for linePos := range cue.Lines {
		if cue.Lines[linePos].IsDrawing() {
			continue
		}
		lines = append(lines, ChunkLine{
			LineNumber: linePos + 1,
			Text:       RenderLine(cue.Lines[linePos]),
		})
	}
	return lines
}
