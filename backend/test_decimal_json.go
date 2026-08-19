package main

import (
	"encoding/json"
	"fmt"
	"log"

	"github.com/shopspring/decimal"
)

// FloatDecimal wraps decimal.Decimal for handling monetary values.
type FloatDecimal struct {
	decimal.Decimal
}

// MarshalJSON serializes FloatDecimal as a JSON number.
func (f FloatDecimal) MarshalJSON() ([]byte, error) {
	if f.Decimal.IsZero() {
		return []byte("0"), nil
	}
	// Convert to string first, then return as raw number
	return []byte(f.Decimal.String()), nil
}

// UnmarshalJSON deserializes FloatDecimal from JSON number or string.
func (f *FloatDecimal) UnmarshalJSON(data []byte) error {
	return f.Decimal.UnmarshalJSON(data)
}

// Float64 returns the decimal value as float64.
func (f FloatDecimal) Float64() float64 {
	return f.Decimal.InexactFloat64()
}

func main() {
	// Test float decimal marshaling
	fd := FloatDecimal{decimal.NewFromFloat(123.45)}
	jsonData, err := json.Marshal(fd)
	if err != nil {
		log.Fatal("Error marshaling:", err)
	}
	fmt.Printf("FloatDecimal(123.45) -> JSON: %s\n", string(jsonData))

	// Test zero value
	fdZero := FloatDecimal{decimal.Zero}
	jsonDataZero, err := json.Marshal(fdZero)
	if err != nil {
		log.Fatal("Error marshaling zero:", err)
	}
	fmt.Printf("FloatDecimal(0) -> JSON: %s\n", string(jsonDataZero))

	// Test unmarshaling
	var fd2 FloatDecimal
	err = json.Unmarshal(jsonData, &fd2)
	if err != nil {
		log.Fatal("Error unmarshaling:", err)
	}
	fmt.Printf("Unmarshaled back: %s\n", fd2.Decimal.String())
}