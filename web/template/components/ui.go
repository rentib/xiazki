package components

import (
	"fmt"

	"xiazki/internal/model"
)

// U builds a URL from parts, e.g. U("/book/", id, "/edit").
func U(parts ...any) string { return fmt.Sprint(parts...) }

const btn = "cursor-pointer whitespace-nowrap rounded-md px-4 py-2 text-sm transition-colors duration-200 focus:outline-none focus:ring-2 "

// Btn is a solid button class for color c.
func Btn(c string) string { return btn + solid[c] }

// Outline is an outlined button class for color c.
func Outline(c string) string { return btn + "border " + outline[c] }

var solid = map[string]string{
	"blue":   "bg-blue text-background hover:bg-blue-light focus:ring-blue-light",
	"green":  "bg-green text-background hover:bg-green-light focus:ring-green-light",
	"gray":   "bg-gray text-background hover:bg-gray-light focus:ring-gray-light",
	"yellow": "bg-yellow text-background hover:bg-yellow-light focus:ring-yellow-light",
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

const (
	Card  = "bg-card text-card-foreground border-gray rounded-md border p-6"
	Field = "bg-background border-gray focus:border-blue-light focus:ring-blue-light block w-full rounded-md border px-3 py-2 focus:outline-none focus:ring-2"
)
