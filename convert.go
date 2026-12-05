package peel

import (
	"encoding"
	"fmt"
	"reflect"
	"strconv"
	"time"
)

// Strings → typed values for query, header and path (docs/diagrams/04-convert.md).
// Lookup order, decided at plan time: ValuesUnmarshaler → TextUnmarshaler
// → time.Duration → reflect.Kind. Pointers are allocated and converted into.

// converter writes values into dst. dst is addressable.
// It receives every value sent; all converters except the ValuesUnmarshaler
// one reject anything but exactly one value.
type converter func(dst reflect.Value, values []string) error

var (
	valuesUnmarshalerType = reflect.TypeFor[ValuesUnmarshaler]()
	textUnmarshalerType   = reflect.TypeFor[encoding.TextUnmarshaler]()
	durationType          = reflect.TypeFor[time.Duration]()
)

// converterFor returns the converter for t, or ok=false if t has none
// (then t may still be structured, or unsupported: complex, chan, func,
// interface, array).
//
// The interface checks use *t, so methods with pointer receivers count;
// dst is always addressable.
func converterFor(t reflect.Type) (c converter, wantsAll bool, ok bool) {
	if t.Kind() == reflect.Pointer {
		elem, wantsAll, ok := converterFor(t.Elem())
		if !ok {
			return nil, false, false
		}
		return pointerConverter(elem), wantsAll, true
	}

	pt := reflect.PointerTo(t)
	switch {
	case pt.Implements(valuesUnmarshalerType):
		return convertValuesUnmarshaler, true, true
	case pt.Implements(textUnmarshalerType):
		return convertTextUnmarshaler, false, true
	case t == durationType:
		return convertDuration, false, true
	}

	switch t.Kind() {
	case reflect.String:
		return convertString, false, true
	case reflect.Bool:
		return convertBool, false, true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return convertInt, false, true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return convertUint, false, true
	case reflect.Float32, reflect.Float64:
		return convertFloat, false, true
	case reflect.Slice:
		if t.Elem().Kind() == reflect.Uint8 {
			return convertBytes, false, true
		}
	}
	return nil, false, false
}

func pointerConverter(elem converter) converter {
	return func(dst reflect.Value, values []string) error {
		if dst.IsNil() {
			dst.Set(reflect.New(dst.Type().Elem()))
		}
		return elem(dst.Elem(), values)
	}
}

func convertValuesUnmarshaler(dst reflect.Value, values []string) error {
	return dst.Addr().Interface().(ValuesUnmarshaler).UnmarshalValues(values...)
}

func convertTextUnmarshaler(dst reflect.Value, values []string) error {
	s, err := single(values)
	if err != nil {
		return err
	}
	return dst.Addr().Interface().(encoding.TextUnmarshaler).UnmarshalText([]byte(s))
}

// convertDuration is only for time.Duration itself: a named type based on it
// is a plain int64.
func convertDuration(dst reflect.Value, values []string) error {
	s, err := single(values)
	if err != nil {
		return err
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return err
	}
	dst.SetInt(int64(d))
	return nil
}

// Kind-based converters: they also work for named types like `type UserID int64`.

func convertString(dst reflect.Value, values []string) error {
	s, err := single(values)
	if err != nil {
		return err
	}
	dst.SetString(s)
	return nil
}

func convertBool(dst reflect.Value, values []string) error {
	s, err := single(values)
	if err != nil {
		return err
	}
	b, err := strconv.ParseBool(s)
	if err != nil {
		return err
	}
	dst.SetBool(b)
	return nil
}

func convertInt(dst reflect.Value, values []string) error {
	s, err := single(values)
	if err != nil {
		return err
	}
	n, err := strconv.ParseInt(s, 10, dst.Type().Bits())
	if err != nil {
		return err
	}
	dst.SetInt(n)
	return nil
}

func convertUint(dst reflect.Value, values []string) error {
	s, err := single(values)
	if err != nil {
		return err
	}
	n, err := strconv.ParseUint(s, 10, dst.Type().Bits())
	if err != nil {
		return err
	}
	dst.SetUint(n)
	return nil
}

func convertFloat(dst reflect.Value, values []string) error {
	s, err := single(values)
	if err != nil {
		return err
	}
	f, err := strconv.ParseFloat(s, dst.Type().Bits())
	if err != nil {
		return err
	}
	dst.SetFloat(f)
	return nil
}

// convertBytes takes the raw bytes of the value, not base64 as in JSON.
func convertBytes(dst reflect.Value, values []string) error {
	s, err := single(values)
	if err != nil {
		return err
	}
	dst.SetBytes([]byte(s))
	return nil
}

func single(values []string) (string, error) {
	if len(values) != 1 {
		return "", fmt.Errorf("%w: want one, got %d", ErrMultipleValues, len(values))
	}
	return values[0], nil
}
