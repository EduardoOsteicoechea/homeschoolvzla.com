package main

import (
	"context"
	"log"
	"os"
	"path/filepath"

	"go.mongodb.org/mongo-driver/bson"
)

var migratedCollections = []string{
	colEoschoolCurriculumProgress,
	colEoschoolCurriculumMaterials,
	colEoschoolCurriculumTutorAssignments,
	colEoschoolHomeworkInk,
	colEoschoolHomeworkLock,
}

// adoptMigratedOwner gives the site admin the owner id that the copied
// eduardoos documents and media folders already carry, so the copy stays
// byte-for-byte and only the admin's own user document is re-keyed.
func (a *App) adoptMigratedOwner(ctx context.Context) error {
	if a.adminEmail == "" {
		return nil
	}
	var admin userDoc
	if err := a.users().FindOne(ctx, bson.M{"email": a.adminEmail}).Decode(&admin); err != nil {
		return nil
	}
	raw, err := a.db.Collection(colEoschoolCurriculumProgress).Distinct(ctx, "owner_user_id", bson.M{})
	if err != nil {
		return err
	}
	var legacy []string
	for _, v := range raw {
		id, _ := v.(string)
		if id == "" || id == admin.ID {
			continue
		}
		n, err := a.users().CountDocuments(ctx, bson.M{"_id": id})
		if err != nil {
			return err
		}
		if n == 0 {
			legacy = append(legacy, id)
		}
	}
	if len(legacy) > 1 {
		legacy = ownersWithMedia(a.mediaRoot, legacy)
	}
	if len(legacy) != 1 {
		if len(legacy) > 1 {
			log.Printf("migrate owner_skip reason=several_owners count=%d", len(legacy))
		}
		return nil
	}
	own, err := a.db.Collection(colEoschoolCurriculumProgress).CountDocuments(ctx, bson.M{"owner_user_id": admin.ID})
	if err != nil {
		return err
	}
	if own > 0 {
		log.Printf("migrate owner_skip reason=admin_has_data")
		return nil
	}
	oldID := admin.ID
	admin.ID = legacy[0]
	if _, err = a.users().DeleteOne(ctx, bson.M{"_id": oldID}); err != nil {
		return err
	}
	if _, err = a.users().InsertOne(ctx, admin); err != nil {
		return err
	}
	if _, err = a.sessions().UpdateMany(ctx, bson.M{"userId": oldID}, bson.M{"$set": bson.M{"revoked": true}}); err != nil {
		return err
	}
	if _, err = a.db.Collection(colEoschoolCurriculumTutorAssignments).UpdateMany(ctx, bson.M{"owner_user_id": oldID}, bson.M{"$set": bson.M{"owner_user_id": admin.ID}}); err != nil {
		return err
	}
	log.Printf("migrate owner_adopted admin=%s", admin.ID)
	return nil
}

// ownersWithMedia keeps the legacy owners whose student media was copied;
// the eduardoos homeschool household is the one that owns the photos.
func ownersWithMedia(mediaRoot string, ids []string) []string {
	var out []string
	for _, id := range ids {
		if st, err := os.Stat(filepath.Join(mediaRoot, "eoschool", "students", id)); err == nil && st.IsDir() {
			out = append(out, id)
		}
	}
	return out
}

func (a *App) logMigratedCounts(ctx context.Context) {
	for _, name := range migratedCollections {
		n, err := a.db.Collection(name).CountDocuments(ctx, bson.M{})
		if err != nil {
			log.Printf("migrate count collection=%s err=%v", name, err)
			continue
		}
		log.Printf("migrate count collection=%s docs=%d", name, n)
	}
	files := 0
	_ = filepath.WalkDir(filepath.Join(a.mediaRoot, "eoschool"), func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files++
		}
		return nil
	})
	log.Printf("migrate count media_files=%d", files)
}
