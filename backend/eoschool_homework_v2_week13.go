package main

import (
	"context"
	"time"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func homeworkV2AutoAssignStudent(studentKey string) bool {
	return studentKey == eoschoolCurriculumDefaultStudentKey || studentKey == adminSelfStudent
}

func (a *App) homeworkV2AdminUser(ctx context.Context) *User {
	if a == nil || a.db == nil {
		return nil
	}
	var admin userDoc
	if err := a.users().FindOne(ctx, bson.M{"role": roleAdmin}).Decode(&admin); err != nil || admin.ID == "" {
		return nil
	}
	return userFromDoc(admin)
}

// ensureHomeworkV2Day60BibleLines publishes and assigns the 6 mm lines Bible sheet for
// day 60 when the student still has rows, a 7 mm lines sheet, or no assignment.
func (a *App) ensureHomeworkV2Day60BibleLines(ctx context.Context, ownerID, studentKey, grade string) {
	if a == nil || a.db == nil || ownerID == "" || studentKey == "" {
		return
	}
	const planDay = 60
	section := "bib"
	assignID := homeworkV2AssignID(ownerID, studentKey, planDay, section)
	var assign homeworkV2AssignDoc
	err := a.homeworkV2Assign().FindOne(ctx, bson.M{"_id": assignID}).Decode(&assign)
	if err == nil {
		var sheet homeworkV2SheetDoc
		if a.homeworkV2Sheets().FindOne(ctx, bson.M{"_id": assign.SheetID}).Decode(&sheet) == nil && homeworkV2SheetHasLines(sheet) && !staleHomeworkV2LinesGrid(sheet) && !staleHomeworkV2LinesAnswers(sheet) && !staleShortAnswerV2Sheet(planDay, section, sheet) && !staleEvidenceSheetOrderV2(sheet) && !staleWeek13QuestionCountV2(planDay, section, sheet) {
			return
		}
	} else if err != mongo.ErrNoDocuments {
		return
	}
	user := a.homeworkV2AdminUser(ctx)
	if user == nil {
		return
	}
	saved, genErr := a.saveGeneratedHomeworkV2Lines(ctx, user, planDay, section, grade)
	if genErr != nil || saved.ID == "" {
		return
	}
	now := time.Now().UTC()
	_, _ = a.homeworkV2Sheets().UpdateOne(ctx, bson.M{"_id": saved.ID}, bson.M{"$set": bson.M{"published": true, "updated_at": now}})
	assign = homeworkV2AssignDoc{
		ID: assignID, OwnerID: ownerID, StudentKey: studentKey,
		Level: grade, PlanDay: planDay, Section: section, SheetID: saved.ID, UpdatedAt: now,
	}
	if assign.Level == "" {
		assign.Level = "3er grado"
	}
	_, _ = a.homeworkV2Assign().ReplaceOne(ctx, bson.M{"_id": assign.ID}, assign, options.Replace().SetUpsert(true))
}

// ensureWeekClassAssign generates, publishes and assigns the creator classes of
// days 60 to 65 for this student when that assignment is still missing.
func (a *App) ensureWeekClassAssign(ctx context.Context, ownerID, studentKey, grade string) {
	if a == nil || a.db == nil || ownerID == "" || studentKey == "" {
		return
	}
	if !homeworkV2AutoAssignStudent(studentKey) {
		return
	}
	user := a.homeworkV2AdminUser(ctx)
	if user == nil {
		return
	}
	for day := 60; day <= 65; day++ {
		for _, section := range pdf.HomeworkSectionIDs(day) {
			if day == 60 && homeworkV2LinesOpenDay(day, section) {
				continue
			}
			classGrade := homeworkV2ClassGrade(grade, section)
			id := homeworkV2AssignID(ownerID, studentKey, day, section)
			var assign homeworkV2AssignDoc
			err := a.homeworkV2Assign().FindOne(ctx, bson.M{"_id": id}).Decode(&assign)
			if err == nil {
				var sheet homeworkV2SheetDoc
				sheetOK := a.homeworkV2Sheets().FindOne(ctx, bson.M{"_id": assign.SheetID}).Decode(&sheet) == nil
				wrongDT1 := sheetOK && section != "bib" && isDT1Grade(sheet.Level) && !isDT1Grade(classGrade)
				if !wrongDT1 && !homeworkV2LinesOpenDay(day, section) {
					continue
				}
				if !wrongDT1 && sheetOK && homeworkV2SheetHasLines(sheet) && !staleHomeworkV2LinesGrid(sheet) && !staleHomeworkV2LinesAnswers(sheet) && !staleShortAnswerV2Sheet(day, section, sheet) && !staleEvidenceSheetOrderV2(sheet) && !staleWeek13QuestionCountV2(day, section, sheet) {
					continue
				}
			} else if err != mongo.ErrNoDocuments {
				continue
			}
			saved, genErr := a.saveGeneratedHomeworkV2(ctx, user, day, section, classGrade)
			if genErr != nil || saved.ID == "" {
				continue
			}
			now := time.Now().UTC()
			_, _ = a.homeworkV2Sheets().UpdateOne(ctx, bson.M{"_id": saved.ID}, bson.M{"$set": bson.M{"published": true, "updated_at": now}})
			assign = homeworkV2AssignDoc{
				ID: id, OwnerID: ownerID, StudentKey: studentKey,
				Level: classGrade, PlanDay: day, Section: section, SheetID: saved.ID, UpdatedAt: now,
			}
			if assign.Level == "" {
				assign.Level = "3er grado"
			}
			_, _ = a.homeworkV2Assign().ReplaceOne(ctx, bson.M{"_id": assign.ID}, assign, options.Replace().SetUpsert(true))
		}
	}
}
