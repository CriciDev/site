package home

import (
	"fmt"
	"strconv"

	"cricidev/site/pages/layout"
)

type Data struct {
	Settings                                 layout.Settings
	Intro                                    string
	Events, Photos, Projects, News, Partners []Entry
}

type Entry struct {
	Title, Summary, URL, Label, Date, DateISO, Image, Alt string
	Width, Height                                         int
}

const defaultIntro = "Uma comunidade aberta pra quem estuda, trabalha ou se interessa por tecnologia. Vem trocar ideias, aprender junto e construir coisas úteis pra região."

func heroPhotos(entries []Entry) []Entry {
	var photos []Entry
	for _, entry := range entries {
		if entry.Image == "" {
			continue
		}
		photos = append(photos, entry)
		if len(photos) == 4 {
			break
		}
	}
	return photos
}

func photoID(position int) string {
	return "registro-" + photoNumber(position)
}

func photoNumber(position int) string {
	return strconv.Itoa(position + 1)
}

func photoLabel(position, count int) string {
	return fmt.Sprintf("Foto %d de %d", position+1, count)
}

func photoDimension(pixels int) string {
	if pixels < 1 {
		return "640"
	}
	return strconv.Itoa(pixels)
}
