package agenda

import (
	"cmp"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"time"

	"cricidev/site/internal/content"
)

var monthNames = [...]string{
	"janeiro", "fevereiro", "março", "abril", "maio", "junho",
	"julho", "agosto", "setembro", "outubro", "novembro", "dezembro",
}

type filters struct {
	Category, Period, View string
	Month                  time.Time
}

func readFilters(query url.Values, now time.Time) (filters, error) {
	f := filters{
		Category: query.Get("categoria"),
		Period:   cmp.Or(query.Get("periodo"), "todos"),
		View:     cmp.Or(query.Get("visualizacao"), "lista"),
		Month:    firstOfMonth(now),
	}
	if !slices.Contains([]string{"todos", "proximos", "realizados", "cancelados"}, f.Period) ||
		!slices.Contains([]string{"lista", "calendario"}, f.View) {
		return filters{}, errors.New("escolha uma visualização e um período válidos")
	}
	if month := query.Get("mes"); month != "" {
		date, err := time.Parse("2006-01", month)
		if err != nil || date.Year() < 1 || date.Format("2006-01") != month {
			return filters{}, errors.New("informe um mês válido, no formato AAAA-MM")
		}
		f.Month = time.Date(date.Year(), date.Month(), 1, 12, 0, 0, 0, localZone)
	}
	return f, nil
}

func firstOfMonth(now time.Time) time.Time {
	local := now.In(localZone)
	return time.Date(local.Year(), local.Month(), 1, 12, 0, 0, 0, localZone)
}

func (f filters) path(view string, month time.Time) string {
	if month.Year() < 1 || month.Year() > 9999 {
		return ""
	}
	query := make(url.Values)
	if f.Category != "" {
		query.Set("categoria", f.Category)
	}
	if f.Period != "todos" {
		query.Set("periodo", f.Period)
	}
	if view == "calendario" {
		query.Set("visualizacao", view)
		query.Set("mes", month.Format("2006-01"))
	}
	if len(query) == 0 {
		return "/eventos"
	}
	return "/eventos?" + query.Encode()
}

type calendarDay struct {
	Day, ISO, Label string
	Today           bool
	Events          []Event
}

type schedule struct {
	Filters             filters
	Categories          []content.Document
	Now                 time.Time
	Upcoming, History   []Event
	MonthEvents         []Event
	Weeks               [][7]calendarDay
	MonthLabel          string
	Previous, Next      string
	ListPath, MonthPath string
}

func buildSchedule(f filters, now time.Time, categories []content.Document, events []Event) schedule {
	s := schedule{
		Filters: f, Categories: categories, Now: now,
		ListPath: f.path("lista", f.Month), MonthPath: f.path("calendario", f.Month),
	}
	nextMonth := f.Month.AddDate(0, 1, 0)
	monthISO := f.Month.Format("2006-01")
	for _, event := range events {
		if f.Category != "" && event.Document.Fields["category"] != f.Category {
			continue
		}
		switch f.Period {
		case "proximos":
			if event.Past(now) || event.Status() == canceled {
				continue
			}
		case "realizados":
			if event.Status() != completed {
				continue
			}
		case "cancelados":
			if event.Status() != canceled {
				continue
			}
		}
		if f.View == "calendario" {
			if event.StartsAt.Format("2006-01") <= monthISO &&
				event.EndsAt.Add(-time.Nanosecond).Format("2006-01") >= monthISO {
				s.MonthEvents = append(s.MonthEvents, event)
			}
			continue
		}
		if event.Past(now) {
			s.History = append(s.History, event)
		} else {
			s.Upcoming = append(s.Upcoming, event)
		}
	}
	slices.Reverse(s.History)
	if f.View == "calendario" {
		s.MonthLabel = monthNames[f.Month.Month()-1] + " de " + strconv.Itoa(f.Month.Year())
		s.Previous = f.path(f.View, f.Month.AddDate(0, -1, 0))
		s.Next = f.path(f.View, nextMonth)
		s.Weeks = buildWeeks(f.Month, now.In(localZone), s.MonthEvents)
	}
	return s
}

func buildWeeks(month, now time.Time, events []Event) [][7]calendarDay {
	weekdayOffset := int(month.Weekday())
	last := month.AddDate(0, 1, -1).Day()
	weeks := make([][7]calendarDay, (weekdayOffset+last+6)/7)
	for day := 1; day <= last; day++ {
		date := month.AddDate(0, 0, day-1)
		iso := date.Format(time.DateOnly)
		cell := calendarDay{
			Day: strconv.Itoa(day), ISO: iso,
			Label: strconv.Itoa(day) + " de " + monthNames[month.Month()-1],
			Today: iso == now.Format(time.DateOnly),
		}
		for _, event := range events {
			if event.StartsAt.Format(time.DateOnly) <= iso &&
				event.EndsAt.Add(-time.Nanosecond).Format(time.DateOnly) >= iso {
				cell.Events = append(cell.Events, event)
			}
		}
		position := weekdayOffset + day - 1
		weeks[position/7][position%7] = cell
	}
	return weeks
}
