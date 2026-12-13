package locales

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// plMonthShort abbreviates the months, as on calendars.
var plMonthShort = [12]string{"sty", "lut", "mar", "kwi", "maj", "cze", "lip", "sie", "wrz", "paź", "lis", "gru"}

var plMonth = [12]struct {
	nominative string
	genitive   string
}{
	{"styczeń", "stycznia"},
	{"luty", "lutego"},
	{"marzec", "marca"},
	{"kwiecień", "kwietnia"},
	{"maj", "maja"},
	{"czerwiec", "czerwca"},
	{"lipiec", "lipca"},
	{"sierpień", "sierpnia"},
	{"wrzesień", "września"},
	{"październik", "października"},
	{"listopad", "listopada"},
	{"grudzień", "grudnia"},
}

func plPlural(n int64, one, few, many string) string {
	if n == 1 {
		return one
	}
	if d, h := n%10, n%100; d >= 2 && d <= 4 && (h < 12 || h > 14) {
		return few
	}
	return many
}

var pl = Messages{
	Lang: "pl",
	Name: "Polski",

	Date: func(t time.Time) string {
		return fmt.Sprintf("%d %s %d", t.Day(), plMonth[t.Month()-1].genitive, t.Year())
	},
	Month: func(t time.Time) string {
		return fmt.Sprintf("%s %d", plMonth[t.Month()-1].nominative, t.Year())
	},

	Layout: Layout{
		Books:       "Książki",
		AddBook:     "Dodaj książkę",
		Profile:     "Profil",
		BackToBooks: "Powrót do książek",
		Status: func(code int) string {
			switch code {
			case http.StatusBadRequest:
				return "Nieprawidłowe żądanie"
			case http.StatusUnauthorized:
				return "Wymagane logowanie"
			case http.StatusForbidden:
				return "Brak dostępu"
			case http.StatusNotFound:
				return "Nie znaleziono"
			case http.StatusMethodNotAllowed:
				return "Niedozwolona metoda"
			case http.StatusRequestEntityTooLarge:
				return "Plik jest za duży"
			case http.StatusTooManyRequests:
				return "Zbyt wiele żądań"
			}
			return "Coś poszło nie tak"
		},
	},

	Components: Components{
		Cancel:  "Anuluj",
		NoBooks: "Nie znaleziono książek.",
		ToRead:  "Do przeczytania",
		Event: Events{
			Finished: "Ukończona",
			Reading:  "W trakcie",
			Dropped:  "Porzucona",
		},
	},

	Books: Books{
		Title:      "Książki",
		SearchHint: "Tytuł, autor, ISBN, tag:…",
		Search:     "Szukaj",
		Filter:     "Filtruj",
		Status:     "Status",
		AllBooks:   "Wszystkie",
		Reading:    "W trakcie",
		Finished:   "Ukończone",
		Dropped:    "Porzucone",
		ToRead:     "Do przeczytania",
		Unread:     "Nieprzeczytane",
	},

	Book: Book{
		Authors:     "Autorzy",
		Publisher:   "Wydawca",
		ISBN:        "ISBN",
		Pages:       "Liczba stron",
		Published:   "Data publikacji",
		Series:      "Seria",
		Language:    "Język",
		Summary:     "Opis",
		ShowMore:    "Pokaż więcej",
		ShowLess:    "Pokaż mniej",
		Translators: "Tłumacze",
		Narrators:   "Lektorzy",
		Tags:        "Znaczniki",

		Events:             "Zdarzenia",
		DeleteEvent:        "Usuń zdarzenie",
		ConfirmDeleteEvent: "Czy na pewno chcesz usunąć to zdarzenie?",

		AddEvent:      "Zdarzenie",
		AddEventHint:  "Dodaj zdarzenie",
		Edit:          "Edytuj",
		EditHint:      "Edytuj książkę",
		Delete:        "Usuń",
		DeleteHint:    "Usuń książkę",
		ConfirmDelete: "Czy na pewno chcesz usunąć tę książkę?",
		ToRead:        "Do przeczytania",
		ToReadHint:    "Dodaj książkę do planowanych",
		OnShelf:       "Na półce",
		OnShelfHint:   "Usuń z planowanych",
		NoRatings:     "Brak ocen",
		Reviews: func(n int64) string {
			return strconv.FormatInt(n, 10) + " " + plPlural(n, "opinia", "opinie", "opinii")
		},
		Ratings:    func(n int64) string { return strconv.FormatInt(n, 10) + " " + plPlural(n, "ocena", "oceny", "ocen") },
		YourRating: "Twoja ocena",

		Date:             "Data",
		UnknownEventType: "Nieznany typ zdarzenia",
		InvalidDate:      "Nieprawidłowa data",
		EventConflict:    "To zdarzenie wchodzi w konflikt z dotychczasowymi zdarzeniami tej książki",
	},

	AddBook: AddBook{
		AddTitle:  "Dodaj książkę",
		EditTitle: "Edytuj książkę",
		Autofill:  "Autouzupełnianie",
		Cancel:    "Anuluj",
		Save:      "Zapisz",

		Title:        "Tytuł",
		Authors:      "Autorzy",
		Tags:         "Znaczniki",
		Translators:  "Tłumacze",
		Narrators:    "Lektorzy",
		Summary:      "Opis",
		ISBN10:       "ISBN-10",
		ISBN13:       "ISBN-13",
		Language:     "Język",
		Publisher:    "Wydawca",
		PublishDate:  "Data publikacji",
		PageCount:    "Liczba stron",
		SeriesName:   "Seria",
		SeriesNumber: "Numer w serii",

		NamesHint:    "Rozdzielani przecinkami",
		TagsHint:     "Rozdzielane przecinkami",
		LanguageHint: "Kod ISO, np. pl",
		DateHint:     "RRRR, RRRR-MM lub RRRR-MM-DD",

		CurrentCover: "Okładka",
		RemoveCover:  "Usuń okładkę",
		Cover:        "Okładka: URL albo plik",
		CoverURLHint: "Pobrana przy zapisie",
		UploadHint:   "Wybierz plik z komputera",
		Upload:       "Wybierz plik",

		TitleRequired:   "Tytuł jest wymagany",
		AuthorsRequired: "Co najmniej jeden autor jest wymagany",
		BadDate:         "Użyj formatu RRRR, RRRR-MM lub RRRR-MM-DD",
		NotPositive:     "Musi być dodatnią liczbą",
		BadISBN10:       "Nieprawidłowy ISBN-10",
		BadISBN13:       "Nieprawidłowy ISBN-13",
		BadCover:        "Nieprawidłowa okładka",
		BadCoverURL:     "Musi to być adres http(s)",
		ISBNTaken:       "Książka o tym numerze ISBN już istnieje",

		CoverNotImage:       "To nie jest obraz JPEG, PNG, WebP ani GIF",
		CoverTooLarge:       "Obraz jest większy niż 10 MB",
		CoverDownloadFailed: "Nie udało się pobrać okładki",
	},

	Autofill: Autofill{
		Title:     "Autouzupełnianie metadanych",
		ISBN:      "ISBN",
		ISBNHint:  "ISBN-10 lub ISBN-13",
		Scan:      "Skanuj kod kreskowy ISBN",
		SearchBy:  "lub, bez ISBN, wyszukaj po",
		BookTitle: "Tytuł",
		Author:    "Autor",
		Starting:  "Uruchamianie kamery…",
		StopScan:  "Zatrzymaj skanowanie",
		Cancel:    "Anuluj",
		Submit:    "Wczytaj",

		SelectBook: "Wybierz książkę",
		Close:      "Zamknij",
		Select:     "Wybierz",
		NoMatches:  "Nie znaleziono pasujących książek",

		BadISBN: "Niepoprawny ISBN",
		Empty:   "Wprowadź ISBN lub tytuł i/lub autora",

		CoverOf:     func(title string) string { return "Okładka „" + title + "”" },
		ISBNOf:      func(isbn string) string { return "ISBN " + isbn },
		PageCount:   func(n int64) string { return strconv.FormatInt(n, 10) + " s." },
		Narrators:   "Lektor(zy)",
		Translators: "Tłumacz(e)",
		Publisher:   "Wydawca",
		Published:   "Data publikacji",
		Language:    "Język",
		Pages:       "Liczba stron",
		ISBN13:      "ISBN-13",
		ISBN10:      "ISBN-10",
		Source:      "Źródło",
	},

	Auth: Auth{
		Login:           "Zaloguj",
		Register:        "Zarejestruj",
		LoginHeading:    "Zaloguj się do xiazki",
		RegisterHeading: "Utwórz konto",
		ToRegister:      "Nie masz konta? Zarejestruj się",
		ToLogin:         "Masz już konto? Zaloguj się",
		FirstUser:       "To pierwsze konto, więc otrzyma uprawnienia administratora.",
		SSO:             "Kontynuuj przez SSO",
		Username:        "Nazwa użytkownika",
		Password:        "Hasło",
		Confirm:         "Potwierdź hasło",
		SignIn:          "Zaloguj",

		BadUsername:        "Nazwa użytkownika musi mieć od 3 do 30 znaków: litery, cyfry, - lub _",
		ShortPassword:      "Hasło musi mieć co najmniej 8 znaków",
		LongPassword:       "Hasło nie może mieć więcej niż 72 bajty",
		Mismatch:           "Podane hasła się nie zgadzają",
		UsernameTaken:      "Ta nazwa użytkownika jest zajęta",
		RegistrationClosed: "Rejestracja jest wyłączona",
		BadLogin:           "Nieprawidłowa nazwa użytkownika lub hasło",
		SSOFailed:          "Logowanie przez SSO nie powiodło się",
	},

	Profile: Profile{
		Title:      "Profil",
		Joined:     func(date string) string { return "Dołączono " + date },
		Stats:      "Statystyki czytania",
		Admin:      "Admin",
		SignOut:    "Wyloguj",
		Appearance: "Wygląd",
		Palette:    "Motyw",
		Palettes:   Palettes{Default: "Domyślny", Gruvbox: "Gruvbox"},
		Mode:       "Tryb",
		Language:   "Język",
		Modes:      Modes{Auto: "Automatyczny", Light: "Jasny", Dark: "Ciemny"},

		ChangePassword:  "Zmień hasło",
		CurrentPassword: "Obecne hasło",
		NewPassword:     "Nowe hasło",
		ConfirmPassword: "Potwierdź nowe hasło",
		UpdatePassword:  "Zmień hasło",

		CurrentRequired:  "Obecne hasło jest wymagane",
		CurrentIncorrect: "Obecne hasło jest nieprawidłowe",
		ConfirmRequired:  "Potwierdź nowe hasło",
		Mismatch:         "Hasła się nie zgadzają",
		PasswordChanged:  "Hasło zostało zmienione",
	},

	Import: Import{
		Title: "Historia czytania",
		Intro: "Dodaj książki, daty czytania, oceny i opinie z pliku CSV. Książki są wyszukiwane po ISBN. " +
			"Wyeksportowany plik można zaimportować ponownie.",
		Format: "Format CSV",
		FormatColumns: "Pierwszy wiersz zawiera nazwy kolumn, w dowolnej kolejności; pozostałe kolumny są pomijane. " +
			"<code>isbn</code> jest wyszukiwany tak jak przy autouzupełnianiu, a każde wypełnione pole formularza książki " +
			"(<code>title</code>, <code>authors</code>, <code>tags</code>, <code>publisher</code>, " +
			"<code>page_count</code>, …) ma pierwszeństwo. Bez ISBN wymagane są " +
			"<code>title</code> i <code>authors</code>.",
		FormatDates: "Daty mają format <code>RRRR-MM-DD</code>: sama <code>start_date</code> oznacza czytanie, " +
			"<code>finish_date</code> lub <code>drop_date</code> — ukończenie lub porzucenie. " +
			"<code>to_read</code> (<code>true</code>/<code>false</code>, <code>yes</code>/<code>no</code>, " +
			"<code>1</code>/<code>0</code>) dodaje książkę do planowanych.",
		FormatRatings: "<code>rating</code> to liczba całkowita od 1 do 10, a <code>review</code> to tekst opinii. " +
			"Istniejąca ocena lub opinia książki zostaje zachowana.",
		Choose: "Wybierz plik CSV",
		NoFile: "Nie wybrano pliku",
		Import: "Importuj",
		Export: "Eksportuj",
		Importing: func(n int) string {
			return "Importowanie " + strconv.Itoa(n) + " " + plPlural(int64(n), "książki", "książek", "książek")
		},
		Line:     func(n int) string { return "wiersz " + strconv.Itoa(n) },
		Imported: func(n int) string { return "zaimportowano: " + strconv.Itoa(n) },
		Warned:   func(n int) string { return "z ostrzeżeniami: " + strconv.Itoa(n) },
		Failed:   func(n int) string { return "nieudane: " + strconv.Itoa(n) },
		Again:    "Importuj kolejny plik",

		ChooseFile:  "Wybierz plik CSV",
		Empty:       "Wybrany plik jest pusty",
		NoKeyColumn: `Pierwszy wiersz musi zawierać kolumnę "isbn" lub "title"`,
		TooMany:     func(max int) string { return fmt.Sprintf("Za dużo wierszy: maksymalnie %d książek na import", max) },
		NoBooks:     "Plik nie zawiera żadnych książek",
		Unreadable:  "Nie udało się odczytać pliku",
		BadCSV:      func(line int, err error) string { return fmt.Sprintf("Wiersz %d: %v", line, err) },
		Expired:     "Import wygasł, prześlij plik ponownie",

		BadISBN:          func(raw string) string { return fmt.Sprintf("nieprawidłowy ISBN %q", raw) },
		NeedTitleAuthors: "bez ISBN wymagane są tytuł i autorzy",
		BadField:         func(column, msg string) string { return column + ": " + strings.ToLower(msg) },
		BadDate: func(column, v string) string {
			return fmt.Sprintf("nieprawidłowa wartość %s %q, użyj RRRR-MM-DD", column, v)
		},
		BadToRead: func(v string) string {
			return fmt.Sprintf("to_read %q nie jest jednym z: true, false, yes, no, 1, 0", v)
		},
		BadRating:       func(v string) string { return fmt.Sprintf("rating %q nie jest liczbą całkowitą od 1 do 10", v) },
		FinishedDropped: "książka nie może być jednocześnie ukończona i porzucona",
		EndBeforeStart:  func(column string) string { return column + " jest wcześniej niż start_date" },
		ReadingToRead:   "czytana książka nie może być w planowanych",
		SameBook:        func(line int) string { return "ta sama książka co w wierszu " + strconv.Itoa(line) },
		RowFailed:       "coś poszło nie tak",
		NotOnline:       "nie znaleziono online, dane z pliku",
		NoCover:         "nie udało się pobrać okładki",
		DatesConflict:   "daty kolidują z już istniejącymi",
		Outcomes: Outcomes{
			Added:      "dodano",
			Existing:   "już w bibliotece",
			NotFound:   "nie znaleziono",
			Incomplete: "niepełne metadane",
			Invalid:    "nieprawidłowe",
			Failed:     "błąd",
		},
	},

	Admin: Admin{
		Title:     "Admin",
		Users:     "Użytkownicy",
		Username:  "Nazwa użytkownika",
		Role:      "Rola",
		Joined:    "Dołączono",
		RoleUser:  "użytkownik",
		RoleAdmin: "administrator",
		Enable:    "Włącz",
		Disable:   "Wyłącz",
		ConfirmDisable: func(username string) string {
			return "Czy na pewno chcesz wyłączyć konto " + username + "? Użytkownik zostanie wylogowany."
		},
		Created:     func(username string) string { return "Utworzono konto " + username },
		DisableSelf: "Nie możesz się wyłączyć :P",
		CreateUser:  "Utwórz użytkownika",
		Password:    "Hasło",
		Create:      "Utwórz",
	},

	Reviews: Reviews{
		Title:     "Opinie",
		CoverOf:   func(title string) string { return "Okładka „" + title + "”" },
		NoRatings: "Brak ocen",
		Ratings: func(n int64) string {
			return strconv.FormatInt(n, 10) + " " + plPlural(n, "ocena", "oceny", "ocen")
		},
		YourReview:   "Twoja opinia",
		YourRating:   "Twoja ocena",
		OutOf10:      func(n int) string { return strconv.Itoa(n) + " na 10" },
		ReviewHint:   "Napisz tu swoją opinię…",
		ReviewLabel:  "Twoja opinia",
		Submit:       "Wyślij opinię",
		Delete:       "Usuń opinię",
		ConfirmTitle: "Usunąć opinię?",
		ConfirmBody:  "Twoja ocena i opinia o tej książce zostaną usunięte.",
		ConfirmFinal: "Tej operacji nie można cofnąć.",
		OtherReviews: "Pozostałe opinie",
	},
	Rename: Rename{
		Hint:          "Zmień nazwę",
		Title:         "Zmień nazwę",
		Name:          "Nazwa",
		Save:          "Zapisz",
		Required:      "Nazwa nie może być pusta",
		ConfirmTitle:  "Na pewno?",
		ConfirmExists: "już istnieje.",
		ConfirmMerge:  "Zmiana nazwy połączy obie pozycje.",
		ConfirmFinal:  "Tej operacji nie można cofnąć.",
		ConfirmAction: "Zmień nazwę",
	},
	Stats: Stats{
		Title:     "Statystyki czytania",
		ThisMonth: "Ten miesiąc",
		ThisYear:  "Ten rok",
		AllTime:   "Od początku",
		From:      "Od",
		To:        "Do",
		Books:     "Książki",
		Pages:     "Strony",
		BooksRead: func(n int64) string {
			return strconv.FormatInt(n, 10) + " " + plPlural(n, "książka", "książki", "książek")
		},
		PagesRead: func(n int64) string {
			return strconv.FormatInt(n, 10) + " " + plPlural(n, "strona", "strony", "stron")
		},
		NoPages: func(n int64) string {
			return plPlural(n, "1 książka nie ma", strconv.FormatInt(n, 10)+" książki nie mają", strconv.FormatInt(n, 10)+" książek nie ma") +
				" liczby stron"
		},
		Empty: "Brak przeczytanych książek w tym okresie.",
		DayLabel: func(t time.Time, withMonth bool) string {
			if withMonth {
				return strconv.Itoa(t.Day()) + " " + plMonthShort[t.Month()-1]
			}
			return strconv.Itoa(t.Day())
		},
		MonthLabel: func(t time.Time, withYear bool) string {
			if withYear {
				return plMonthShort[t.Month()-1] + " " + strconv.Itoa(t.Year())
			}
			return plMonthShort[t.Month()-1]
		},
	},
}
