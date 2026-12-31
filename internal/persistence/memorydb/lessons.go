package memorydb

import (
	"context"
	"encoding/json"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// What agents have learned (docs/adr/0036, 12). A project has a few dozen of them, so they are read together.

func (d *DB) PutLesson(ctx context.Context, project string, l persistence.MemoryLesson) error {
	is, err := json.Marshal(l)
	if err == nil {
		_, err = d.db.ExecContext(ctx, `INSERT INTO memory_lessons (project, id, made, lesson) VALUES ($1, $2, $3, $4)
			ON CONFLICT (project, id) DO UPDATE SET lesson = excluded.lesson`, project, l.ID, l.Made.UTC().UnixMilli(), string(is))
	}
	if err != nil {
		return d.fail("PutLesson", err)
	}
	return nil
}

func (d *DB) Lessons(ctx context.Context, project string) (all []persistence.MemoryLesson, err error) {
	err = read(ctx, d.db, `SELECT lesson FROM memory_lessons WHERE project = $1 ORDER BY made DESC, id`, args{project}, func(scan func(...any) error) error {
		var is string
		if err := scan(&is); err != nil {
			return err
		}
		var l persistence.MemoryLesson
		err := json.Unmarshal([]byte(is), &l)
		all = append(all, l)
		return err
	})
	if err != nil {
		return nil, d.fail("Lessons", err)
	}
	return all, nil
}

func (d *DB) PutLessonWord(ctx context.Context, project string, w persistence.MemoryLessonWord) error {
	_, err := d.db.ExecContext(ctx, `INSERT INTO memory_lesson_words (project, lesson, who, word, ticket, why, at) VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (project, lesson, who, word, ticket) DO UPDATE SET why = excluded.why, at = excluded.at`,
		project, w.Lesson, w.Who, w.Word, w.Ticket, w.Why, w.At.UTC().UnixMilli())
	if err != nil {
		return d.fail("PutLessonWord", err)
	}
	return nil
}

func (d *DB) LessonWords(ctx context.Context, project string) (all []persistence.MemoryLessonWord, err error) {
	err = read(ctx, d.db, `SELECT lesson, who, word, ticket, why, at FROM memory_lesson_words WHERE project = $1 ORDER BY at, lesson, who, word, ticket`, args{project}, func(scan func(...any) error) error {
		var w persistence.MemoryLessonWord
		var at int64
		err := scan(&w.Lesson, &w.Who, &w.Word, &w.Ticket, &w.Why, &at)
		w.At = time.UnixMilli(at).UTC()
		all = append(all, w)
		return err
	})
	if err != nil {
		return nil, d.fail("LessonWords", err)
	}
	return all, nil
}
