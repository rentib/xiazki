package locales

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
}
