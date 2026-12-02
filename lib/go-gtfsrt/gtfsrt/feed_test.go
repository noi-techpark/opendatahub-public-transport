// SPDX-FileCopyrightText: 2024 NOI Techpark <digital@noi.bz.it>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package gtfsrt

import (
	"encoding/json"
	"testing"
)

func TestSerializeJSONEmptyFeedHasEntityArray(t *testing.T) {
	fm := NewFeedMessage()
	data, err := fm.Serialize(FormatJSON)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if got := string(raw["entity"]); got != "[]" {
		t.Fatalf(`entity = %s, want []`, got)
	}
	if fm.Entity != nil {
		t.Fatal("Serialize must not modify the feed")
	}

	back, err := Deserialize(data, FormatJSON)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Entity) != 0 {
		t.Fatalf("round trip: %d entities, want 0", len(back.Entity))
	}
}
