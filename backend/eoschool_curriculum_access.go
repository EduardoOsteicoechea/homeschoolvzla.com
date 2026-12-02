package main

import (
	"context"
	"net/http"
)

// resolveEoschoolCurriculumOwner returns the data-owner id for studentKey as
// seen by actor. A tutor uses an assignment, then their own namespace. A
// student only reaches the child linked to the account. A coordinator reaches
// the children of the tutors assigned to that account.
func (a *App) resolveEoschoolCurriculumOwner(ctx context.Context, actor *User, studentKey string) (string, bool, error) {
	if actor == nil {
		return "", false, nil
	}
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	if studentKey == "" {
		return "", false, nil
	}
	switch actor.Role {
	case roleStudent:
		if actor.StudentKey != studentKey {
			return "", false, nil
		}
		return a.eoschoolCurriculum.OwnerByStudentKey(ctx, studentKey)
	case roleCoordinator:
		for _, tutorID := range actor.TutorIDs {
			asg, ok, err := a.curriculumTutors.GetByTutorStudent(ctx, tutorID, studentKey)
			if err != nil {
				return "", false, err
			}
			if ok {
				return asg.OwnerUserID, true, nil
			}
		}
		return "", false, nil
	default:
		asg, ok, err := a.curriculumTutors.GetByTutorStudent(ctx, actor.ID, studentKey)
		if err != nil {
			return "", false, err
		}
		if ok {
			return asg.OwnerUserID, true, nil
		}
		return actor.ID, true, nil
	}
}

func (a *App) canAccessEoschoolCurriculumOwnerStudent(ctx context.Context, actor *User, ownerUserID, studentKey string) (bool, error) {
	if actor == nil || ownerUserID == "" {
		return false, nil
	}
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	switch actor.Role {
	case roleStudent:
		if actor.StudentKey != studentKey {
			return false, nil
		}
		owner, found, err := a.eoschoolCurriculum.OwnerByStudentKey(ctx, studentKey)
		return found && owner == ownerUserID, err
	case roleCoordinator:
		for _, tutorID := range actor.TutorIDs {
			ok, err := a.curriculumTutors.HasAssignment(ctx, tutorID, ownerUserID, studentKey)
			if err != nil || ok {
				return ok, err
			}
		}
		return false, nil
	default:
		if actor.ID == ownerUserID {
			return true, nil
		}
		return a.curriculumTutors.HasAssignment(ctx, actor.ID, ownerUserID, studentKey)
	}
}

func (a *App) adminOwnsStudent(ctx context.Context, adminID, studentKey string) bool {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	if adminID == "" || studentKey == "" || a.eoschoolCurriculum == nil {
		return false
	}
	students, err := a.eoschoolCurriculum.ListStudents(ctx, adminID)
	if err != nil {
		return false
	}
	for _, student := range students {
		if student.StudentKey == studentKey {
			return true
		}
	}
	return false
}

func (a *App) requireEoschoolCurriculumOwner(w http.ResponseWriter, r *http.Request, studentKey string) (*User, string, bool) {
	user, _, ok := a.requireHomescoolMaterialsAccess(w, r)
	if !ok {
		return nil, "", false
	}
	ownerID, found, err := a.resolveEoschoolCurriculumOwner(r.Context(), user, studentKey)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return nil, "", false
	}
	if !found {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return nil, "", false
	}
	return user, ownerID, true
}

func (a *App) canAccessEoschoolCurriculumMaterial(ctx context.Context, actor *User, m EoschoolCurriculumMaterial) (bool, error) {
	if actor == nil {
		return false, nil
	}
	return a.canAccessEoschoolCurriculumOwnerStudent(ctx, actor, m.OwnerUserID, m.StudentKey)
}

func (a *App) listStudentAccountChild(ctx context.Context, user *User) ([]EoschoolCurriculumStudent, error) {
	key := normalizeEoschoolCurriculumStudentKey(user.StudentKey)
	if key == "" || a.eoschoolCurriculum == nil {
		return []EoschoolCurriculumStudent{}, nil
	}
	owner, found, err := a.eoschoolCurriculum.OwnerByStudentKey(ctx, key)
	if err != nil || !found {
		return []EoschoolCurriculumStudent{}, err
	}
	doc, found, err := a.eoschoolCurriculum.Get(ctx, owner, key)
	if err != nil || !found {
		return []EoschoolCurriculumStudent{}, err
	}
	return []EoschoolCurriculumStudent{doc.studentView()}, nil
}

func (a *App) listEoschoolCurriculumStudentsVisible(ctx context.Context, user *User) ([]EoschoolCurriculumStudent, error) {
	if user.Role == roleStudent {
		return a.listStudentAccountChild(ctx, user)
	}
	own := []EoschoolCurriculumStudent{}
	var err error
	if user.Role != roleCoordinator {
		own, err = a.eoschoolCurriculum.ListStudents(ctx, user.ID)
		if err != nil {
			return nil, err
		}
	}
	relinked := false
	for _, s := range own {
		if s.PhotoObjectKey != "" {
			continue
		}
		if a.adoptStudentProfilePhoto(ctx, user, s.StudentKey) {
			relinked = true
		}
	}
	if relinked {
		own, err = a.eoschoolCurriculum.ListStudents(ctx, user.ID)
		if err != nil {
			return nil, err
		}
	}
	out := make([]EoschoolCurriculumStudent, 0, len(own)+4)
	seen := map[string]struct{}{}
	for _, s := range own {
		seen[s.StudentKey] = struct{}{}
		out = append(out, s)
	}
	assigned := []EoschoolCurriculumTutorAssignment{}
	if user.Role == roleCoordinator {
		for _, tutorID := range user.TutorIDs {
			rows, listErr := a.curriculumTutors.ListByTutor(ctx, tutorID)
			if listErr != nil {
				return nil, listErr
			}
			assigned = append(assigned, rows...)
		}
	} else {
		assigned, err = a.curriculumTutors.ListByTutor(ctx, user.ID)
		if err != nil {
			return nil, err
		}
	}
	for _, asg := range assigned {
		if _, dup := seen[asg.StudentKey]; dup {
			continue
		}
		doc, found, err := a.eoschoolCurriculum.Get(ctx, asg.OwnerUserID, asg.StudentKey)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		if doc.PhotoObjectKey == "" {
			if owner, ok := a.userByID(ctx, asg.OwnerUserID); ok && a.adoptStudentProfilePhoto(ctx, userFromDoc(owner), doc.StudentKey) {
				if again, againFound, againErr := a.eoschoolCurriculum.Get(ctx, asg.OwnerUserID, asg.StudentKey); againErr == nil && againFound {
					doc = again
				}
			}
		}
		seen[asg.StudentKey] = struct{}{}
		out = append(out, doc.studentView())
	}
	return out, nil
}
