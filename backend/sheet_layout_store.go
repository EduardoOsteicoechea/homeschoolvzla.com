package main

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type sheetLayoutDoc struct {
	Day       int             `bson:"day"`
	Section   string          `bson:"section"`
	Layout    pdf.SheetLayout `bson:"layout"`
	UpdatedAt time.Time       `bson:"updatedAt"`
}

type layoutHit struct {
	ok     bool
	layout pdf.SheetLayout
}

var layoutMem sync.Map

func (a *App) sheetLayouts() *mongo.Collection {
	return a.db.Collection("sheet_layouts")
}

func layoutMemKey(day int, section string) string {
	return section + "/" + strconv.Itoa(day)
}

func (a *App) loadSheetLayout(ctx context.Context, day int, section string) (pdf.SheetLayout, bool) {
	var doc sheetLayoutDoc
	err := a.sheetLayouts().FindOne(ctx, bson.M{"day": day, "section": section}).Decode(&doc)
	if err != nil || doc.Layout.Grid != "day49" {
		return pdf.SheetLayout{}, false
	}
	return doc.Layout, true
}

func (a *App) publishedSheetLayout(day int, section string) (pdf.SheetLayout, bool) {
	key := layoutMemKey(day, section)
	if row, ok := layoutMem.Load(key); ok {
		hit, _ := row.(layoutHit)
		return hit.layout, hit.ok
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	layout, ok := a.loadSheetLayout(ctx, day, section)
	layoutMem.Store(key, layoutHit{ok: ok, layout: layout})
	return layout, ok
}

func (a *App) saveSheetLayout(ctx context.Context, day int, section string, layout pdf.SheetLayout) error {
	_, err := a.sheetLayouts().UpdateOne(ctx,
		bson.M{"day": day, "section": section},
		bson.M{"$set": sheetLayoutDoc{Day: day, Section: section, Layout: layout, UpdatedAt: time.Now().UTC()}},
		options.Update().SetUpsert(true),
	)
	if err != nil {
		return err
	}
	layoutMem.Store(layoutMemKey(day, section), layoutHit{ok: true, layout: layout})
	return nil
}

func (a *App) publishedEvidencePhotos(day int, section string) ([]string, bool) {
	layout, ok := a.publishedSheetLayout(day, section)
	if !ok {
		return nil, false
	}
	for _, sheet := range layout.Sheets {
		if sheet.Kind != "evidencias" {
			continue
		}
		photos := make([]string, 6)
		for i := 0; i < len(sheet.Photos) && i < 6; i++ {
			photos[i] = sheet.Photos[i]
		}
		return photos, true
	}
	return nil, false
}
