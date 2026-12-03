package bot

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/irbgeo/irregular-verbs-tgbot/internal/service"
)

// "lay" is both the base of lay and the past of lie, so the shown form is named.
func TestRenderLearnAnchorHasFormLabel(t *testing.T) {
	cases := map[string]string{
		"base":       "🎓 lay (инфинитив)",
		"past":       "🎓 lay (past)",
		"participle": "🎓 lay (past participle)",
	}
	for kind, want := range cases {
		v := service.View{
			Screen: service.ScreenQuiz,
			Quiz: &service.QuizView{
				Mode:        "learn",
				Format:      "input",
				Base:        "lie",
				AnchorKind:  kind,
				AnchorValue: "lay",
				TargetKind:  "base",
			},
		}
		text, _ := render(&v)
		require.Contains(t, text, want, "kind %s: text = %q", kind, text)
	}
}
