package components

import (
	"context"
	"fmt"
	"time"

	"xiazki/internal/i18n"
	"xiazki/internal/model"
)

// U builds a URL from parts, e.g. U("/book/", id, "/edit").
func U(parts ...any) string { return fmt.Sprint(parts...) }

const btn = "cursor-pointer whitespace-nowrap rounded-md px-4 py-2 text-sm transition-colors duration-200 focus:outline-none focus:ring-2 "

// Btn is a solid button class for color c.
func Btn(c string) string { return btn + solid[c] }

// Outline is an outlined button class for color c.
func Outline(c string) string { return btn + "border " + outline[c] }

// action is a toolbar button for an equal-width cell wrapped in @container.
// Phones show only the icon (wrap the label in ActionLabel). From sm up the
// label shows: below the icon when the cell is narrow, beside it from 7.5rem.
const action = "flex h-full min-h-11 w-full min-w-0 cursor-pointer items-center justify-center gap-2 rounded-md px-2 text-sm leading-tight transition-colors duration-200 focus:outline-none focus:ring-2 sm:min-h-14 sm:flex-col sm:gap-1 sm:px-1 sm:text-xs @min-[7.5rem]:min-h-11 @min-[7.5rem]:flex-row @min-[7.5rem]:gap-2 @min-[7.5rem]:px-2 @min-[7.5rem]:text-sm "

// ActionLabel hides an Action's label on phones (kept for screen readers).
const ActionLabel = "sr-only sm:not-sr-only"

// Action is a solid toolbar button class for color c.
func Action(c string) string { return action + solid[c] }

// ActionOutline is an outlined toolbar button class for color c.
func ActionOutline(c string) string { return action + "border " + outline[c] }

var solid = map[string]string{
	"blue":   "bg-blue text-background hover:bg-blue-light focus:ring-blue-light",
	"green":  "bg-green text-background hover:bg-green-light focus:ring-green-light",
	"gray":   "bg-gray text-background hover:bg-gray-light focus:ring-gray-light",
	"yellow": "bg-yellow text-background hover:bg-yellow-light focus:ring-yellow-light",
	"red":    "bg-red text-background hover:opacity-80 focus:ring-red-light",
}

var outline = map[string]string{
	"blue":    "border-blue text-blue hover:bg-blue hover:text-background focus:ring-blue-light",
	"green":   "border-green text-green hover:bg-green hover:text-background focus:ring-green-light",
	"red":     "border-red text-red hover:bg-red hover:text-background focus:ring-red-light",
	"yellow":  "border-yellow text-yellow hover:bg-yellow hover:text-background focus:ring-yellow-light",
	"gray":    "border-gray hover:bg-background2 focus:ring-gray-light",
	"onshelf": "border-yellow bg-yellow text-background hover:bg-background hover:text-yellow focus:ring-yellow-light",
}

// EventColor is the badge color class for an event type.
var EventColor = map[model.EventType]string{
	model.EventFinished: "border-blue-light bg-blue",
	model.EventReading:  "border-green-light bg-green",
	model.EventDropped:  "border-red-light bg-red",
}

// EventLabel is an event type's name in ctx's language.
func EventLabel(ctx context.Context, t model.EventType) string {
	switch t {
	case model.EventFinished:
		return i18n.T(ctx).Components.Event.Finished
	case model.EventReading:
		return i18n.T(ctx).Components.Event.Reading
	case model.EventDropped:
		return i18n.T(ctx).Components.Event.Dropped
	}
	return string(t)
}

const (
	Card  = "bg-card text-card-foreground rounded-md border p-6"
	Field = "bg-background border-gray focus:border-blue-light focus:ring-blue-light block w-full rounded-md border px-3 py-2 focus:outline-none focus:ring-2"
)

func bookmarkFill(on bool) string {
	if on {
		return "currentColor"
	}
	return "none"
}

// PublishDate renders a book's partial publish date (YYYY, YYYY-MM or
// YYYY-MM-DD) in ctx's language; anything else is shown as stored.
func PublishDate(ctx context.Context, b *model.Book) string {
	if t, err := time.Parse("2006-01-02", b.PublishDate); err == nil {
		return i18n.T(ctx).Date(t)
	}
	if t, err := time.Parse("2006-01", b.PublishDate); err == nil {
		return i18n.T(ctx).Month(t)
	}
	return b.PublishDate
}
