package service

import (
	"context"
	"strings"
)

// StartLearn opens the training session, or the empty screen if nothing is
// eligible.
func (s *Service) StartLearn(ctx context.Context, userID int64) (View, error) {
	u, err := s.load(ctx, userID)
	if err != nil {
		return View{}, err
	}
	v, ok := s.beginLearn(u)
	if !ok {
		u.State = State{Screen: string(ScreenLearnEmpty)}
		v = View{Screen: ScreenLearnEmpty}
	}
	err = s.save(ctx, u)
	if err != nil {
		return View{}, err
	}
	return v, nil
}

// LearnChoose handles a tapped option in learn mode (choice format only).
func (s *Service) LearnChoose(ctx context.Context, p LearnChooseParams) (View, error) {
	u, err := s.load(ctx, p.UserID)
	if err != nil {
		return View{}, err
	}
	if !s.inLearn(u) || s.wordFormat(u, u.State.Session.Base) != FormatChoice {
		return View{}, nil
	}
	sess := u.State.Session
	if p.Idx < 0 || p.Idx >= len(sess.Options) {
		return View{}, nil
	}
	v, _ := s.verb(sess.Base)
	// the tapped option is correct if it matches any variant of the target form
	// (multi-variant forms are split across several buttons).
	checkTargetArgs := checkTargetArgs{
		Kind:    sess.TargetKind,
		Input:   sess.Options[p.Idx],
		Variant: u.Settings.Variant,
	}
	ok := s.checkTarget(v, checkTargetArgs)
	resolveLearnArgs := resolveLearnArgs{
		U:  u,
		OK: ok,
	}
	return s.resolveLearn(ctx, resolveLearnArgs)
}

// beginLearn sets up a learn session on u (mutating State) and returns the
// quiz View. ok is false and u is left unchanged when there is nothing to
// learn (caller decides what to show).
func (s *Service) beginLearn(u *User) (View, bool) {
	base, ok := s.pickLearnWord(u, nil)
	if !ok {
		return View{}, false
	}
	sess := &Session{
		Mode: "learn",
		Base: base,
		Recent: []string{
			base,
		},
	}
	s.startStudyWord(u, base)
	s.buildRound(u, sess)
	u.State = State{
		Screen:  string(ScreenQuiz),
		Session: sess,
	}
	return View{
		Screen: ScreenQuiz,
		Quiz:   s.learnQuestion(u, sess),
	}, true
}

// pickLearnWord chooses the next word: 90% study / 10% learned, empty group
// falls back to the other, the cooldown ring is excluded unless that empties
// the candidates.
func (s *Service) pickLearnWord(u *User, recent []string) (string, bool) {
	study, learned := s.learnPool(u)
	if len(study) == 0 && len(learned) == 0 {
		return "", false
	}
	var group []string
	if s.rng(100) < 90 {
		group = study
	} else {
		group = learned
	}
	if len(group) == 0 {
		// The chosen group is empty; the other is non-empty (both-empty
		// returned above), so fall back to study/learned — whichever has words.
		if len(study) > 0 {
			group = study
		} else {
			group = learned
		}
	}
	cand := excluding(group, recent)
	if len(cand) == 0 {
		cand = group
	}
	return cand[s.rng(len(cand))], true
}

// learnPool returns study and learned bases in catalog order (deterministic).
func (s *Service) learnPool(u *User) (study, learned []string) {
	for _, b := range s.allBases {
		w, ok := u.Words[b]
		if !ok {
			continue
		}
		switch w.Status {
		case StatusStudy:
			study = append(study, b)
		case StatusLearned:
			learned = append(learned, b)
		}
	}
	return study, learned
}

func excluding(items, exclude []string) []string {
	if len(exclude) == 0 {
		return items
	}
	set := make(map[string]bool, len(exclude))
	for _, e := range exclude {
		set[e] = true
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		if !set[it] {
			out = append(out, it)
		}
	}
	return out
}

// startStudyWord initializes a study word's mode to 1 the first time «Учить»
// trains it. Lists add words as study/mode0; Учить owns the mode and starts
// them at mode 1 (choice). Words from Тест are already mode 1; mode 2 and
// learned are left untouched.
func (s *Service) startStudyWord(u *User, base string) {
	w := u.Words[base]
	if w.Status == StatusStudy && w.Mode == 0 {
		w.Mode = 1
		u.Words[base] = w
	}
}

// buildRound picks the anchor and target kinds for sess.Base and, for choice
// format, fills sess.Options.
func (s *Service) buildRound(u *User, sess *Session) {
	v, _ := s.verb(sess.Base)
	variant := u.Settings.Variant

	kinds := []string{
		KindBase,
		KindPast,
		KindParticiple,
	}
	anchor := s.rng(len(kinds))
	// the target is one of the two other forms: asking the shown form is no question
	target := s.rng(len(kinds) - 1)
	if target >= anchor {
		target++
	}
	sess.AnchorKind = kinds[anchor]
	sess.TargetKind = kinds[target]

	sess.Options = nil
	if s.wordFormat(u, sess.Base) == FormatChoice {
		formArgs := formArgs{
			Kind:    sess.TargetKind,
			Variant: variant,
		}
		sess.Options = s.formOptions(v, formArgs)
	}
}

func (s *Service) wordFormat(u *User, base string) string {
	w := u.Words[base]
	if w.Status == StatusStudy && w.Mode == 1 {
		return FormatChoice
	}
	return FormatInput
}

// formOptions returns the choice buttons for a form target, shuffled: every
// variant of the correct form, every variant of the word's two other forms, and
// up to 2 of the word's own common mistakes. Multi-variant forms (e.g.
// was/were) contribute one button per variant. Duplicates (case-insensitive)
// are dropped, so a verb whose forms coincide — or whose mistakes repeat a form
// — yields fewer buttons.
func (s *Service) formOptions(v *Verb, args formArgs) []string {
	opts := []string{}
	seen := map[string]bool{}
	add := func(val string) {
		n := norm(val)
		if val == "" || seen[n] {
			return
		}
		seen[n] = true
		opts = append(opts, val)
	}
	// the correct form, one button per variant
	for _, f := range formVariants(v, args) {
		add(f)
	}
	// the word's remaining forms (the two kinds other than the asked one),
	// again one button per variant
	for _, k := range []string{
		KindBase,
		KindPast,
		KindParticiple,
	} {
		if k != args.Kind {
			other := formArgs{
				Kind:    k,
				Variant: args.Variant,
			}
			for _, f := range formVariants(v, other) {
				add(f)
			}
		}
	}
	// up to 2 of the word's own common mistakes (skipping any that duplicate
	// a form already present)
	added := 0
	for _, m := range v.CommonMistakes {
		if added >= 2 {
			break
		}
		before := len(opts)
		add(m)
		if len(opts) > before {
			added++
		}
	}
	return s.shuffle(opts)
}

// formVariants returns each variant of a form as its own string (base has one;
// past/participle may have several, e.g. was/were → ["was", "were"]). Choice
// buttons are built from these, one button per variant.
func formVariants(v *Verb, args formArgs) []string {
	switch args.Kind {
	case KindBase:
		return []string{v.Base}
	case KindPast:
		return v.Past[args.Variant]
	default: // KindParticiple
		return v.Participle[args.Variant]
	}
}

func (s *Service) learnQuestion(u *User, sess *Session) *QuizView {
	v, _ := s.verb(sess.Base)
	variant := u.Settings.Variant
	anchorArgs := formArgs{
		Kind:    sess.AnchorKind,
		Variant: variant,
	}
	return &QuizView{
		Base:        sess.Base,
		Mode:        "learn",
		Format:      s.wordFormat(u, sess.Base),
		AnchorKind:  sess.AnchorKind,
		AnchorValue: formValue(v, anchorArgs),
		TargetKind:  sess.TargetKind,
		Options:     sess.Options,
		Repeat:      u.Words[sess.Base].Status == StatusLearned,
	}
}

func formValue(v *Verb, args formArgs) string {
	switch args.Kind {
	case KindBase:
		return v.Base
	case KindPast:
		return strings.Join(v.Past[args.Variant], "/")
	default: // KindParticiple
		return strings.Join(v.Participle[args.Variant], "/")
	}
}

func (s *Service) inLearn(u *User) bool {
	return u != nil &&
		u.State.Screen == string(ScreenQuiz) &&
		u.State.Session != nil &&
		u.State.Session.Mode == "learn"
}

func (s *Service) checkTarget(v *Verb, args checkTargetArgs) bool {
	switch args.Kind {
	case KindBase:
		return normBase(args.Input) == norm(v.Base)
	case KindPast:
		return matchForm(args.Input, v.Past[args.Variant])
	default: // KindParticiple
		return matchForm(args.Input, v.Participle[args.Variant])
	}
}

// resolveLearn applies the ladder, advances, and (on failure/reveal) attaches
// the correct-forms feedback.
func (s *Service) resolveLearn(ctx context.Context, args resolveLearnArgs) (View, error) {
	u := args.U
	sess := u.State.Session
	v, _ := s.verb(sess.Base)
	s.markSolved(u)
	learnLadderArgs := learnLadderArgs{
		Base: sess.Base,
		OK:   args.OK,
	}
	s.learnLadder(u, learnLadderArgs)
	out := s.advanceLearn(u)
	result := AnswerIncorrect
	switch {
	case args.OK:
		result = AnswerCorrect
	case args.Reveal:
		result = AnswerHint
	}
	feedbackForArgs := feedbackForArgs{
		Variant: u.Settings.Variant,
		Result:  result,
	}
	out.Feedback = feedbackFor(v, feedbackForArgs)
	err := s.save(ctx, u)
	if err != nil {
		return View{}, err
	}
	return out, nil
}

// learnLadder applies the Leitner transition for base after a round result.
func (s *Service) learnLadder(u *User, args learnLadderArgs) {
	w := u.Words[args.Base]
	switch {
	case w.Status == StatusStudy && w.Mode == 1:
		if args.OK {
			w.Box++
			if w.Box == BoxMax {
				w.Mode = 2
				w.Box = 0
			}
		} else {
			w.Box = 0
		}
	case w.Status == StatusStudy && w.Mode == 2:
		if args.OK {
			w.Box++
			if w.Box == BoxMax {
				w.Status = StatusLearned
				w.Mode = 0
				w.Box = 0
			}
		} else {
			w.Box = 0
		}
	case w.Status == StatusLearned:
		if !args.OK {
			w.Status = StatusStudy
			w.Mode = 2
			w.Box = 0
		}
	}
	u.Words[args.Base] = w
}

// advanceLearn moves to the next word (mutating u); pool never empties mid-
// session, but the empty screen is returned defensively.
func (s *Service) advanceLearn(u *User) View {
	sess := u.State.Session
	base, ok := s.pickLearnWord(u, sess.Recent)
	if !ok {
		u.State = State{Screen: string(ScreenLearnEmpty)}
		return View{Screen: ScreenLearnEmpty}
	}
	sess.Base = base
	sess.Recent = pushRecent(sess.Recent, base)
	s.startStudyWord(u, base)
	s.buildRound(u, sess)
	return View{
		Screen: ScreenQuiz,
		Quiz:   s.learnQuestion(u, sess),
	}
}

func pushRecent(recent []string, base string) []string {
	recent = append(recent, base)
	if len(recent) > 5 {
		recent = recent[len(recent)-5:]
	}
	return recent
}

// learnText handles a typed answer in learn mode (input format only).
func (s *Service) learnText(ctx context.Context, args learnTextArgs) (View, error) {
	u := args.U
	sess := u.State.Session
	if s.wordFormat(u, sess.Base) != FormatInput {
		return View{}, nil // choice mode: ignore typed text
	}
	v, _ := s.verb(sess.Base)
	checkTargetArgs := checkTargetArgs{
		Kind:    sess.TargetKind,
		Input:   args.Text,
		Variant: u.Settings.Variant,
	}
	ok := s.checkTarget(v, checkTargetArgs)
	resolveLearnArgs := resolveLearnArgs{
		U:  u,
		OK: ok,
	}
	return s.resolveLearn(ctx, resolveLearnArgs)
}
