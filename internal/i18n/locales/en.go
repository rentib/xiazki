package locales

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// en is the default language. It must fill every field: other languages fall
// back to it for anything they leave out.
var en = Messages{
	Lang: "en",
	Name: "English",

	Date:  func(t time.Time) string { return t.Format("January 2, 2006") },
	Month: func(t time.Time) string { return t.Format("January 2006") },

	Layout: Layout{
		Books:       "Books",
		AddBook:     "Add Book",
		Profile:     "Profile",
		BackToBooks: "Back to books",
		Status: func(code int) string {
			s := http.StatusText(code)
			if code == http.StatusInternalServerError || s == "" {
				return "Something went wrong"
			}
			return s[:1] + strings.ToLower(s[1:]) // "Not found"
		},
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
		EventConflict:    "That date conflicts with your other events for this book",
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
		ISBNTaken:       "A book with this ISBN already exists",

		CoverNotImage:       "Not a JPEG, PNG, WebP or GIF image",
		CoverTooLarge:       "Image is larger than 10 MB",
		CoverDownloadFailed: "Couldn't download the cover",
	},

	Autofill: Autofill{
		Title:     "Autofill Book Information",
		ISBN:      "ISBN",
		ISBNHint:  "ISBN-10 or ISBN-13",
		Scan:      "Scan ISBN barcode",
		SearchBy:  "or, without an ISBN, search by",
		BookTitle: "Title",
		Author:    "Author",
		Starting:  "Starting camera…",
		StopScan:  "Stop scanning",
		Cancel:    "Cancel",
		Submit:    "Autofill",

		SelectBook: "Select a book",
		Close:      "Close",
		Select:     "Select",
		NoMatches:  "No matches found",

		BadISBN: "Invalid ISBN format",
		Empty:   "Enter an ISBN, or a title and/or author",

		CoverOf:     func(title string) string { return "Cover of " + title },
		ISBNOf:      func(isbn string) string { return "ISBN " + isbn },
		PageCount:   func(n int64) string { return strconv.FormatInt(n, 10) + " p" },
		Narrators:   "Narrator(s)",
		Translators: "Translator(s)",
		Publisher:   "Publisher",
		Published:   "Published",
		Language:    "Language",
		Pages:       "Pages",
		ISBN13:      "ISBN-13",
		ISBN10:      "ISBN-10",
		Source:      "Source",
	},

	Auth: Auth{
		Login:           "Login",
		Register:        "Register",
		LoginHeading:    "Sign in to xiazki",
		RegisterHeading: "Create your account",
		ToRegister:      "Don't have an account? Register",
		ToLogin:         "Already have an account? Sign in",
		FirstUser:       "This is the first account, so it becomes the admin.",
		SSO:             "Sign in with SSO",
		Username:        "Username",
		Password:        "Password",
		Confirm:         "Confirm password",
		SignIn:          "Sign in",

		BadUsername:        "Username must be 3-30 letters, digits, '_', '.' or '-'",
		ShortPassword:      "Password must be at least 8 characters",
		LongPassword:       "Password must be at most 72 bytes",
		Mismatch:           "Passwords don't match",
		UsernameTaken:      "Username already taken",
		RegistrationClosed: "Registration is closed",
		BadLogin:           "Invalid username or password",
		SSOFailed:          "SSO login failed",
	},

	Profile: Profile{
		Title:      "Profile",
		Joined:     func(date string) string { return "Joined " + date },
		Stats:      "Reading stats",
		Admin:      "Admin",
		SignOut:    "Sign out",
		Appearance: "Appearance",
		Palette:    "Palette",
		Palettes:   Palettes{Default: "Default", Gruvbox: "Gruvbox"},
		Mode:       "Mode",
		Language:   "Language",
		Modes:      Modes{Auto: "Auto", Light: "Light", Dark: "Dark"},

		ChangePassword:  "Change password",
		CurrentPassword: "Current password",
		NewPassword:     "New password",
		ConfirmPassword: "Confirm new password",
		UpdatePassword:  "Update Password",

		CurrentRequired:  "Current password is required",
		CurrentIncorrect: "Current password is incorrect",
		ConfirmRequired:  "Please confirm your new password",
		Mismatch:         "Passwords do not match",
		PasswordChanged:  "Password changed",
	},

	Import: Import{
		Title: "Reading history",
		Intro: "Add books, reading dates, ratings and reviews from a CSV file. Books are looked up by ISBN. " +
			"An export can be imported again.",
		Format: "CSV format",
		FormatColumns: "A header row names the columns, in any order; others are ignored. " +
			"<code>isbn</code> is looked up like autofill does, and any add-book field you fill in " +
			"(<code>title</code>, <code>authors</code>, <code>tags</code>, <code>publisher</code>, " +
			"<code>page_count</code>, …) takes priority. Without an ISBN, " +
			"<code>title</code> and <code>authors</code> are needed.",
		FormatDates: "Dates are <code>YYYY-MM-DD</code>: <code>start_date</code> alone means reading, " +
			"<code>finish_date</code> or <code>drop_date</code> means finished or dropped. " +
			"<code>to_read</code> (<code>true</code>/<code>false</code>, <code>yes</code>/<code>no</code>, " +
			"<code>1</code>/<code>0</code>) puts the book on your to-read shelf.",
		FormatRatings: "<code>rating</code> is a whole number from 1 to 10, and <code>review</code> is text. " +
			"A rating or review you already have for the book is kept.",
		Choose:    "Choose CSV",
		NoFile:    "No file chosen",
		Import:    "Import",
		Export:    "Export",
		Importing: func(n int) string { return "Importing " + strconv.Itoa(n) + " books" },
		Line:      func(n int) string { return "line " + strconv.Itoa(n) },
		Imported:  func(n int) string { return strconv.Itoa(n) + " imported" },
		Warned:    func(n int) string { return strconv.Itoa(n) + " with warnings" },
		Failed:    func(n int) string { return strconv.Itoa(n) + " failed" },
		Again:     "Import another file",

		ChooseFile:  "Choose a CSV file",
		Empty:       "The file is empty",
		NoKeyColumn: `The header row needs an "isbn" or a "title" column`,
		TooMany:     func(max int) string { return fmt.Sprintf("Too many rows: at most %d books per import", max) },
		NoBooks:     "The file has no books",
		Unreadable:  "Couldn't read the file",
		BadCSV:      func(line int, err error) string { return fmt.Sprintf("Line %d: %v", line, err) },
		Expired:     "Import expired, upload the file again",

		BadISBN:          func(raw string) string { return fmt.Sprintf("invalid ISBN %q", raw) },
		NeedTitleAuthors: "without an ISBN, title and authors are needed",
		BadField:         func(column, msg string) string { return column + ": " + strings.ToLower(msg) },
		BadDate:          func(column, v string) string { return fmt.Sprintf("invalid %s %q, use YYYY-MM-DD", column, v) },
		BadToRead:        func(v string) string { return fmt.Sprintf("to_read %q is not true, false, yes, no, 1 or 0", v) },
		BadRating:        func(v string) string { return fmt.Sprintf("rating %q is not a whole number from 1 to 10", v) },
		FinishedDropped:  "a book can't be both finished and dropped",
		EndBeforeStart:   func(column string) string { return column + " is before start_date" },
		ReadingToRead:    "a book being read can't be on the to-read shelf",
		SameBook:         func(line int) string { return "same book as line " + strconv.Itoa(line) },
		RowFailed:        "something went wrong",
		NotOnline:        "not found online, details from the file",
		NoCover:          "cover couldn't be downloaded",
		DatesConflict:    "dates conflict with ones you already have",
		Outcomes: Outcomes{
			Added:      "added",
			Existing:   "already in library",
			NotFound:   "not found",
			Incomplete: "incomplete metadata",
			Invalid:    "invalid",
			Failed:     "error",
		},
	},

	Admin: Admin{
		Title:          "Admin",
		Users:          "Users",
		Username:       "Username",
		Role:           "Role",
		Joined:         "Joined",
		RoleUser:       "user",
		RoleAdmin:      "admin",
		Enable:         "Enable",
		Disable:        "Disable",
		ConfirmDisable: func(username string) string { return "Disable " + username + "? They will be logged out." },
		Created:        func(username string) string { return "Created " + username },
		DisableSelf:    "You can't disable yourself",
		CreateUser:     "Create user",
		Password:       "Password",
		Create:         "Create",
	},

	Reviews: Reviews{
		Title:     "Reviews",
		CoverOf:   func(title string) string { return "Cover of " + title },
		NoRatings: "No ratings yet",
		Ratings: func(n int64) string {
			if n == 1 {
				return "1 rating"
			}
			return strconv.FormatInt(n, 10) + " ratings"
		},
		YourReview:   "Your Review",
		YourRating:   "Your rating",
		OutOf10:      func(n int) string { return strconv.Itoa(n) + " of 10" },
		ReviewHint:   "Write your review here...",
		ReviewLabel:  "Your review",
		Submit:       "Submit Review",
		Delete:       "Delete Review",
		ConfirmTitle: "Delete your review?",
		ConfirmBody:  "Your rating and review of this book will be removed.",
		ConfirmFinal: "This can't be undone.",
		OtherReviews: "Other Reviews",
	},
	Rename: Rename{
		Hint:          "Rename",
		Title:         "Rename",
		Name:          "Name",
		Save:          "Save",
		Required:      "The name can't be empty",
		ConfirmTitle:  "Are you sure?",
		ConfirmExists: "already exists.",
		ConfirmMerge:  "Renaming will merge the two.",
		ConfirmFinal:  "This can't be undone.",
		ConfirmAction: "Rename",
	},
	Stats: Stats{
		Title:     "Reading stats",
		ThisMonth: "This month",
		ThisYear:  "This year",
		AllTime:   "All time",
		From:      "From",
		To:        "To",
		Books:     "Books",
		Pages:     "Pages",
		BooksRead: func(n int64) string {
			if n == 1 {
				return "1 book"
			}
			return strconv.FormatInt(n, 10) + " books"
		},
		PagesRead: func(n int64) string {
			if n == 1 {
				return "1 page"
			}
			return strconv.FormatInt(n, 10) + " pages"
		},
		NoPages: func(n int64) string {
			if n == 1 {
				return "1 book has no page count"
			}
			return strconv.FormatInt(n, 10) + " books have no page count"
		},
		Empty: "No finished books in this period.",
		DayLabel: func(t time.Time, withMonth bool) string {
			if withMonth {
				return t.Format("Jan 2")
			}
			return t.Format("2")
		},
		MonthLabel: func(t time.Time, withYear bool) string {
			if withYear {
				return t.Format("Jan 2006")
			}
			return t.Format("Jan")
		},
	},
}
