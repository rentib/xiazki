package locales

import "strconv"

// en is the default language. It must fill every field: other languages fall
// back to it for anything they leave out.
var en = Messages{
	Lang: "en",

	Layout: Layout{
		Books:       "Books",
		AddBook:     "Add Book",
		Profile:     "Profile",
		BackToBooks: "Back to books",
	},

	Components: Components{
		Cancel:  "Cancel",
		NoBooks: "No books found.",
		ToRead:  "To Read",
		Event: Events{
			Finished: "Finished",
			Reading:  "Reading",
			Dropped:  "Dropped",
		},
	},

	Books: Books{
		Title:      "Books",
		SearchHint: "Title, author, ISBN, tag:…",
		Search:     "Search books",
		Filter:     "Filter books",
		Status:     "Status",
		AllBooks:   "All books",
		Reading:    "Reading",
		Finished:   "Finished",
		Dropped:    "Dropped",
		ToRead:     "To read",
		Unread:     "Unread",
	},

	Book: Book{
		Authors:     "Authors",
		Publisher:   "Publisher",
		ISBN:        "ISBN",
		Pages:       "Pages",
		Published:   "Published",
		Series:      "Series",
		Language:    "Language",
		Summary:     "Summary",
		ShowMore:    "Show more",
		ShowLess:    "Show less",
		Translators: "Translators",
		Narrators:   "Narrators",
		Tags:        "Tags",

		Events:             "Events",
		DeleteEvent:        "Delete event",
		ConfirmDeleteEvent: "Delete this event?",

		AddEvent:      "Add Event",
		AddEventHint:  "Add event",
		Edit:          "Edit",
		EditHint:      "Edit book",
		Delete:        "Delete",
		DeleteHint:    "Delete book",
		ConfirmDelete: "Are you sure you want to delete this book?",
		ToRead:        "To read",
		ToReadHint:    "Add to your to-read shelf",
		OnShelf:       "On shelf",
		OnShelfHint:   "Remove from your to-read shelf",
		NoRatings:     "No ratings yet",
		Reviews:       func(n int64) string { return strconv.FormatInt(n, 10) + " Reviews" },
		Ratings:       func(n int64) string { return strconv.FormatInt(n, 10) + " Ratings" },
		YourRating:    "Your Rating",

		Date:             "Date",
		UnknownEventType: "Unknown event type",
		InvalidDate:      "Invalid date",
	},
}
