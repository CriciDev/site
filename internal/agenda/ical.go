package agenda

import (
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var calendarEscaper = strings.NewReplacer(
	"\\", "\\\\", ";", "\\;", ",", "\\,",
	"\r\n", "\\n", "\r", "\\n", "\n", "\\n",
)

func calendarText(event Event, canonical string) string {
	u, err := url.Parse(canonical)
	host := "criciumadevs.com.br"
	if err == nil && u.Hostname() != "" {
		host = u.Hostname()
	}
	status := "CONFIRMED"
	if event.Status() == canceled {
		status = "CANCELLED"
	}
	stamp := event.UpdatedAt
	if stamp.IsZero() {
		stamp = time.Unix(0, 0)
	}
	const icalDate = "20060102T150405Z"
	description := event.Document.Fields["summary"]
	if notice := event.Document.Fields["notice"]; notice != "" {
		description += "\n\n" + notice
	}
	lines := []string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//Criciuma Devs//Agenda//PT-BR",
		"BEGIN:VEVENT",
		"UID:evento-" + strconv.FormatInt(event.Document.ID, 10) + "@" + host,
		"DTSTAMP:" + stamp.UTC().Format(icalDate),
		"SEQUENCE:" + strconv.FormatInt(event.Document.Revision, 10),
		"DTSTART:" + event.StartsAt.UTC().Format(icalDate),
		"DTEND:" + event.EndsAt.UTC().Format(icalDate),
		"STATUS:" + status,
		"SUMMARY:" + calendarEscaper.Replace(event.Document.Title),
		"DESCRIPTION:" + calendarEscaper.Replace(description),
		"URL:" + canonical,
	}
	if place := event.Document.Fields["place"]; place != "" {
		lines = append(lines, "LOCATION:"+calendarEscaper.Replace(place))
	}
	lines = append(lines, "END:VEVENT", "END:VCALENDAR")
	var body strings.Builder
	for _, line := range lines {
		writeCalendarLine(&body, line)
	}
	return body.String()
}

// RFC 5545 measures the length of a folded line in bytes, including the continuation space.
func writeCalendarLine(body *strings.Builder, line string) {
	length := 0
	for _, r := range line {
		size := utf8.RuneLen(r)
		if length+size > 75 {
			body.WriteString("\r\n ")
			length = 1
		}
		body.WriteRune(r)
		length += size
	}
	body.WriteString("\r\n")
}
