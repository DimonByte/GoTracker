package web

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
)

// Goals and challenges: "52 books this year", "300 episodes this year",
// "finish 10 titles from my backlog", "get my planned list down to 50".
// Progress shows on the home page, the Goals page and in Wrapped.

func (s *Server) goalsPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	gs := s.Store.Goals(u.ID)
	for i := range gs {
		s.Store.GoalProgress(u.ID, &gs[i])
	}
	s.render(w, "goals", s.page(r, "Goals", "goals", map[string]any{"Goals": gs, "Year": time.Now().Year()}))
}

// goalTitle is the goal said in words ("52 books in 2027").
func goalTitle(g core.Goal) string {
	what := "titles"
	if g.Type != "" {
		what = strings.ToLower(g.Type.Info().Name)
	}
	unit := "episodes / chapters"
	if g.Type != "" && g.Type.Info().Unit != "" {
		unit = strings.ToLower(g.Type.Info().Unit) + "s"
	}
	n := strconv.Itoa(g.Target)
	switch g.Kind {
	case core.GoalUnits:
		return n + " " + unit + " in " + strconv.Itoa(g.Year)
	case core.GoalBacklog:
		return "Finish " + n + " " + what + " from my backlog"
	case core.GoalPlanDown:
		return "Planned " + what + " down to " + n
	}
	return n + " " + what + " in " + strconv.Itoa(g.Year)
}

func (s *Server) goalsPost(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	g := core.Goal{Kind: r.FormValue("kind"), Type: core.MediaType(r.FormValue("type")), Title: strings.TrimSpace(r.FormValue("title"))}
	g.Target, _ = strconv.Atoi(r.FormValue("target"))
	g.Year, _ = strconv.Atoi(r.FormValue("year"))
	switch g.Kind {
	case core.GoalFinish, core.GoalUnits, core.GoalBacklog, core.GoalPlanDown:
	default:
		redirectMsg(w, r, "/goals", "", "Pick what kind of goal it is")
		return
	}
	if g.Type != "" && !g.Type.Valid() {
		g.Type = ""
	}
	if g.Target < 0 || g.Target > 1000000 || (g.Target == 0 && g.Kind != core.GoalPlanDown) {
		redirectMsg(w, r, "/goals", "", "Give the goal a number")
		return
	}
	if g.Kind == core.GoalFinish || g.Kind == core.GoalUnits {
		if g.Year < 1970 || g.Year > 2200 {
			g.Year = time.Now().Year()
		}
	} else {
		g.Year = 0
	}
	if len(g.Title) > 120 {
		g.Title = g.Title[:120]
	}
	if g.Title == "" {
		g.Title = goalTitle(g)
	}
	if err := s.Store.SaveGoal(u.ID, g); err != nil {
		redirectMsg(w, r, "/goals", "", err.Error())
		return
	}
	redirectMsg(w, r, "/goals", "Goal added: "+g.Title, "")
}

func (s *Server) goalDelete(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	_ = s.Store.DeleteGoal(u.ID, id)
	redirectMsg(w, r, "/goals", "Goal removed", "")
}

// yearGoals are the goals for one year (for Wrapped), with their progress.
func (s *Server) yearGoals(u *core.User, year int) []core.Goal {
	var out []core.Goal
	for _, g := range s.Store.Goals(u.ID) {
		if g.Year == year {
			s.Store.GoalProgress(u.ID, &g)
			out = append(out, g)
		}
	}
	return out
}
