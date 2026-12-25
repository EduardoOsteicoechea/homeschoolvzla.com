package main

import (
	"context"
	"time"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// ensureWeekClassAssign generates, publishes and assigns the creator classes of
// days 60 to 65 for this student when that assignment is still missing.
func (a *App) ensureWeekClassAssign(ctx context.Context, ownerID, studentKey, grade string) {
	if a == nil || a.db == nil || ownerID == "" || studentKey == "" {
		return
	}
	if studentKey != eoschoolCurriculumDefaultStudentKey {
		return
	}
	var admin userDoc
	if err := a.users().FindOne(ctx, bson.M{"role": roleAdmin}).Decode(&admin); err != nil || admin.ID == "" {
		return
	}
	user := userFromDoc(admin)
	for day := 60; day <= 65; day++ {
		for _, section := range pdf.HomeworkSectionIDs(day) {
			id := homeworkV2AssignID(ownerID, studentKey, day, section)
			err := a.homeworkV2Assign().FindOne(ctx, bson.M{"_id": id}).Err()
			if err == nil {
				continue
			}
			if err != mongo.ErrNoDocuments {
				continue
			}
			saved, genErr := a.saveGeneratedHomeworkV2(ctx, user, day, section, grade)
			if genErr != nil || saved.ID == "" {
				continue
			}
			now := time.Now().UTC()
			_, _ = a.homeworkV2Sheets().UpdateOne(ctx, bson.M{"_id": saved.ID}, bson.M{"$set": bson.M{"published": true, "updated_at": now}})
			assign := homeworkV2AssignDoc{
				ID: id, OwnerID: ownerID, StudentKey: studentKey,
				Level: grade, PlanDay: day, Section: section, SheetID: saved.ID, UpdatedAt: now,
			}
			if assign.Level == "" {
				assign.Level = "3er grado"
			}
			_, _ = a.homeworkV2Assign().ReplaceOne(ctx, bson.M{"_id": assign.ID}, assign, options.Replace().SetUpsert(true))
		}
	}
}
