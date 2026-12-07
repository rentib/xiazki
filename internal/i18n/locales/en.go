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

	AddBook: AddBook{
		AddTitle:  "Add Book",
		EditTitle: "Edit Book",
		Autofill:  "Autofill",
		Cancel:    "Cancel",
		Save:      "Save",

		Title:        "Title",
		Authors:      "Authors",
		Tags:         "Tags",
		Translators:  "Translators",
		Narrators:    "Narrators",
		Summary:      "Summary",
		ISBN10:       "ISBN-10",
		ISBN13:       "ISBN-13",
		Language:     "Language",
		Publisher:    "Publisher",
		PublishDate:  "Publish Date",
		PageCount:    "Page Count",
		SeriesName:   "Series Name",
		SeriesNumber: "Series Number",

		NamesHint:    "Separate names with commas",
		TagsHint:     "Separate tags with commas",
		LanguageHint: "ISO code, e.g. en",
		DateHint:     "YYYY, YYYY-MM or YYYY-MM-DD",

		CurrentCover: "Current cover",
		RemoveCover:  "Remove cover",
		Cover:        "Cover: URL or upload",
		CoverURLHint: "Downloaded when you save",
		UploadHint:   "Upload an image",
		Upload:       "Upload",

		TitleRequired:   "Title is required",
		AuthorsRequired: "At least one author is required",
		BadDate:         "Use YYYY, YYYY-MM or YYYY-MM-DD",
		NotPositive:     "Must be a positive number",
		BadISBN10:       "Invalid ISBN-10",
		BadISBN13:       "Invalid ISBN-13",
		BadCover:        "Invalid cover",
		BadCoverURL:     "Must be an http(s) URL",
	},
}
