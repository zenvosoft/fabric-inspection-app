package handlers

import (
	"fmt"
	"sort"
	"strconv"
	"time"

	"zenvosoft.com/fabric-inspection-app/internal/domain"
	"zenvosoft.com/fabric-inspection-app/internal/platform/fault"
	"zenvosoft.com/fabric-inspection-app/internal/platform/web"
)

// withID passes the record number of the address to a handler.
func withID(h func(c *web.Ctx, id int64) error) web.Handler {
	return func(c *web.Ctx) error {
		id, err := c.PathID()
		if err != nil {
			return err
		}
		return h(c, id)
	}
}

// done finishes a button-only request: an error goes back to the page the
// button was on, success leads to a page with a message.
func done(c *web.Ctx, err error, to, message string) error {
	if err != nil {
		return err
	}
	return c.Redirect(to, "ok", message)
}

// save runs a change for a form page. Mistakes of the user show the form again.
func save(c *web.Ctx, f *web.Form, change func() (to, message string, err error), again func() error) error {
	if f.OK() {
		to, message, err := change()
		if err == nil {
			return c.Redirect(to, "ok", message)
		}
		if !f.Absorb(err) {
			return err
		}
	}
	return again()
}

// formFault turns the errors of a small form without its own page into one
// message, which is shown on the page the form came from.
func formFault(f *web.Form) error {
	if f.OK() {
		return nil
	}
	messages := make([]string, 0, len(f.Errors))
	for _, m := range f.Errors {
		messages = append(messages, m)
	}
	sort.Strings(messages)
	return fault.Invalid("", "%s", messages[0])
}

func queryID(c *web.Ctx, name string) int64 {
	id, err := strconv.ParseInt(c.Query(name), 10, 64)
	if err != nil || id < 1 {
		return 0
	}
	return id
}

// queryDate reads a local calendar date from the address, or the zero time.
func queryDate(c *web.Ctx, name string) time.Time {
	t, err := time.ParseInLocation("2006-01-02", c.Query(name), time.Local)
	if err != nil {
		return time.Time{}
	}
	return t
}

// period reads from and to, by default the given number of days up to today.
func period(c *web.Ctx, days int) (from, to time.Time) {
	if to = queryDate(c, "to"); to.IsZero() {
		to = domain.Today()
	}
	if from = queryDate(c, "from"); from.IsZero() || from.After(to) {
		from = to.AddDate(0, 0, 1-days)
	}
	return from, to
}

// queryForm prefills a filter form from the address.
func queryForm(c *web.Ctx, names ...string) *web.Form {
	values := map[string]string{}
	for _, n := range names {
		values[n] = c.Query(n)
	}
	return web.NewForm(values)
}

func exportLink(c *web.Ctx, path string) string {
	if c.R.URL.RawQuery == "" {
		return path
	}
	return path + "?" + c.R.URL.RawQuery
}

func options(values []string) []web.Option {
	out := make([]web.Option, 0, len(values))
	for _, v := range values {
		out = append(out, web.Option{Value: v, Label: v})
	}
	return out
}

func labelOf(list []web.Option, value string) string {
	for _, o := range list {
		if o.Value == value {
			return o.Label
		}
	}
	return value
}

// stamp formats a time for exports and the API; zero gives "".
func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func whole[T int | int64](n T) string { return strconv.FormatInt(int64(n), 10) }

func fixed(v float64, digits int) string { return strconv.FormatFloat(v, 'f', digits, 64) }

// number prints an optional number for a form field; zero gives "".
func number(v float64) string {
	if v == 0 {
		return ""
	}
	return web.FormatFloat(v)
}

func path(format string, id int64) string { return fmt.Sprintf(format, id) }
