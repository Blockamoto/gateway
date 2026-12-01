package main

import (
	"context"
	"testing"
)

func TestInscriptionLocatorRunConsent080(t *testing.T) {
	for _, test := range []struct {
		name  string
		armed bool
		ids   *bool
		want  bool
	}{
		{"enabled", true, boolPointer(true), true},
		{"disabled", true, boolPointer(false), false},
		{"parent_off", false, boolPointer(true), false},
		{"default", true, nil, releaseInscriptionLocatorsAvailable()},
	} {
		t.Run(test.name, func(t *testing.T) {
			a := runTestApp(t)
			request := indexRunRequest{Consumers: []indexRunSelection{{Index: "inscriptions", Armed: test.armed, indexRunOptions: indexRunOptions{Mode: "lean", ConventionalIDs: test.ids}}}}
			if _, err := a.prepareIndexRun(request); err != nil {
				t.Fatal(err)
			}
			if got := indexRunOptionalWorkAllowed(a.dataDir, inscriptionLocatorIndex); got != test.want {
				t.Fatalf("private locator consent = %t, want %t", got, test.want)
			}
			guard := a.indexRunConsumerContext(context.Background(), "inscriptions")
			if err := checkIndexConsumerPublication(guard, a.dataDir, inscriptionLocatorIndex); (err == nil) != test.want {
				t.Fatalf("publication did not enforce parent and optional-ID consent: %v", err)
			}
			if indexRunOptionalWorkAllowed(a.dataDir, "tx-locator") {
				t.Fatal("private output armed the unrelated complete locator")
			}
		})
	}
}

func TestInscriptionLocatorUsesActiveAdmission080(t *testing.T) {
	a := runTestApp(t)
	request := indexRunRequest{Consumers: []indexRunSelection{{Index: "inscriptions", Armed: true, indexRunOptions: indexRunOptions{Mode: "lean", ConventionalIDs: boolPointer(true)}}}}
	doc, err := a.prepareIndexRun(request)
	if err != nil {
		t.Fatal(err)
	}
	progress := indexRunProgress{Index: "inscriptions", From: 792435, To: 792436, Height: -1, AdmissionState: "admitted"}
	doc.Run = &indexRunRecord{ID: "private-locator-consent", State: "running", AdmissionRevision: 1, Request: doc.Prepared, Consumers: []indexRunProgress{progress}}
	a.indexRunMu.Lock()
	a.indexRunState = doc
	err = a.persistIndexRunLocked()
	a.indexRunMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	guard := a.indexRunConsumerContext(context.Background(), "inscriptions", progress)
	request.Consumers[0].ConventionalIDs = boolPointer(false)
	if _, err := a.prepareIndexRun(request); err != nil {
		t.Fatal(err)
	}
	if err := checkIndexConsumerPublication(guard, a.dataDir, inscriptionLocatorIndex); err != nil {
		t.Fatal("staging optional-ID Off changed the already admitted writer", err)
	}
	// The durable parent state is checked again at publication, even though the
	// optional output remains part of the paused request.
	a.indexRunMu.Lock()
	a.indexRunState.Run.State = "paused"
	err = a.persistIndexRunLocked()
	a.indexRunMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if err := checkIndexConsumerPublication(guard, a.dataDir, inscriptionLocatorIndex); err == nil {
		t.Fatal("paused parent allowed publication")
	}
	a.indexRunMu.Lock()
	a.indexRunState.Run.State = "complete"
	err = a.persistIndexRunLocked()
	a.indexRunMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if indexRunOptionalWorkAllowed(a.dataDir, inscriptionLocatorIndex) {
		t.Fatal("completed run masked the staged optional-ID Off choice")
	}
}
