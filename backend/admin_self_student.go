package main

import (
	"context"
	"strings"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

func (a *App) ensureAdminSelfStudent(ctx context.Context) error {
	if a == nil || a.db == nil || a.eoschoolCurriculum == nil {
		return nil
	}
	email := strings.ToLower(strings.TrimSpace(a.adminEmail))
	if email == "" {
		email = adminSelfEmail
	}
	var admin userDoc
	err := a.users().FindOne(ctx, bson.M{"email": email}).Decode(&admin)
	if err == mongo.ErrNoDocuments && email != adminSelfEmail {
		err = a.users().FindOne(ctx, bson.M{"email": adminSelfEmail}).Decode(&admin)
	}
	if err == mongo.ErrNoDocuments {
		return nil
	}
	if err != nil {
		return err
	}
	key := adminSelfStudent
	_, found, err := a.eoschoolCurriculum.Get(ctx, admin.ID, key)
	if err != nil {
		return err
	}
	if !found {
		first, last := adminSelfNames(admin)
		doc := EoschoolCurriculumProgressDoc{
			OwnerUserID:  admin.ID,
			StudentKey:   key,
			FirstName:    first,
			LastName:     last,
			DisplayName:  eoschoolCurriculumDisplayName(first, last),
			Age:          30,
			Grade:        gradeDT1,
			SectionsDone: []string{},
		}
		if _, err = a.eoschoolCurriculum.CreateStudent(ctx, doc); err != nil {
			return err
		}
	} else {
		_, err = a.eoschoolCurriculum.UpdateStudent(ctx, admin.ID, key, func(doc *EoschoolCurriculumProgressDoc) error {
			doc.Grade = gradeDT1
			if doc.Age < 3 {
				doc.Age = 30
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	if strings.TrimSpace(admin.StudentKey) == "" {
		_, err = a.users().UpdateOne(ctx, bson.M{"_id": admin.ID}, bson.M{"$set": bson.M{"studentKey": key}})
	}
	return err
}

func adminSelfNames(admin userDoc) (string, string) {
	name := strings.TrimSpace(admin.Username)
	if name == "" {
		name = strings.TrimSpace(strings.Split(admin.Email, "@")[0])
	}
	if name == "" {
		return "Eduardo", "Osteicoechea"
	}
	return name, "Osteicoechea"
}
