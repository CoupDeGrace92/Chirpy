package auth

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestGetBearerToken(t *testing.T) {
	var tests = []struct {
		name     string
		header   http.Header
		outToken string
		outError error
	}{
		{
			name: "Base all good",
			header: http.Header{
				"Authorization": []string{"Bearer testtoken"},
				"Content-Type":  []string{"application/json"},
				"User-Agent":    []string{"BootDev-Client/1.0"},
			},
			outToken: "testtoken",
			outError: nil,
		},
		{
			name: "No auth",
			header: http.Header{
				"Content-Type": []string{"application/json"},
				"User-Agent":   []string{"BootDev-Client/1.0"},
			},
			outToken: "",
			outError: fmt.Errorf("No values in the authorization header"),
		},
		{
			name: "Empty Auth",
			header: http.Header{
				"Authorization": []string{},
				"Content-Type":  []string{"application/json"},
				"User-Agent":    []string{"BootDev-Client/1.0"},
			},
			outToken: "",
			outError: fmt.Errorf("No values in the authorization header"),
		},
		{
			name: "No bearer",
			header: http.Header{
				"Authorization": []string{"testtoken"},
				"Content-Type":  []string{"application/json"},
				"User-Agent":    []string{"BootDev-Client/1.0"},
			},
			outToken: "",
			outError: fmt.Errorf("Missing or improperly formatted token: testtoken"),
		},
		{
			name: "Too many items in bearer",
			header: http.Header{
				"Authorization": []string{"bearer testtoken whatisthis"},
				"Content-Type":  []string{"application/json"},
				"User-Agent":    []string{"BootDev-Client/1.0"},
			},
			outToken: "",
			outError: fmt.Errorf("Missing or improperly formatted token: bearer testtoken whatisthis"),
		},
	}
	for _, tc := range tests {
		token, err := GetBearerToken(tc.header)
		if tc.outToken != token {
			t.Errorf("Expected token: %v =/= recieved token: %v", token, tc.outToken)
		}
		if (err == nil) != (tc.outError == nil) || (err != nil && err.Error() != tc.outError.Error()) {
			t.Errorf("Expected error: %v =/= actual error: %v", tc.outError, err)
		}
	}
}

func TestJWTPackage(t *testing.T) {
	var tests = []struct {
		name       string
		diffUser   bool //generates a different uuid for the client if true
		diffSecret bool //generates a different secret if true
		outID      bool //set to true if the userID should be equal to the validated JWT output
		expired    bool
	}{
		//table of test cases
		{
			name:  "Base case - should work",
			outID: true,
		},
		{
			name:       "Incorrect secret",
			diffSecret: true,
		},
		{
			name:     "Incorrect user",
			diffUser: true,
		},
	}
	duration := time.Minute
	for _, testcase := range tests {
		t.Run(testcase.name, func(t *testing.T) {
			uID := uuid.New()
			serverTokenString, err1 := MakeJWT(uID, "Pa55W0rd", duration)
			clientToken := serverTokenString
			var err2 error
			if testcase.expired == true {
				duration = -1 * duration
			}
			if testcase.diffUser == true && testcase.diffSecret == true {
				clientToken, err2 = MakeJWT(uuid.New(), "password", duration)
				if err2 != nil {
					fmt.Printf("Error generating bad client token for test case: %s", testcase.name)
				}
			} else if testcase.diffUser == true {
				clientToken, err2 = MakeJWT(uuid.New(), "Pa55W0rd", duration)
				if err2 != nil {
					fmt.Printf("Error generating bad client token for test case: %s", testcase.name)
				}
			} else if testcase.diffSecret == true {
				clientToken, err2 = MakeJWT(uID, "password", duration)
				if err2 != nil {
					fmt.Printf("Error generating bad client token for test case: %s", testcase.name)
				}
			}
			id, err3 := ValidateJWT(clientToken, "Pa55W0rd")
			switch {
			case testcase.diffUser == true:
				if id == uID {
					t.Errorf("Expecting different uuids: %v", id)
				}
				if err3 != nil {
					t.Errorf("Expecting nil error from ValidateJWT, instead: %v", err3)
				}
				if err1 != nil || err2 != nil {
					t.Errorf("Expecting no errors in making jwt, instead: %v, %v", err1, err2)
				}

			case testcase.diffSecret == true:
				if id != uuid.Nil {
					t.Errorf("Expecting a nil uuid, instead got: %v", id)
				}
				if err3 == nil {
					t.Errorf("Expecting non-nil error from ValidateJWT, instead: %v", err3)
				}
				if err1 != nil || err2 != nil {
					t.Errorf("Expecting no errors in making jwt, instead: %v, %v", err1, err2)
				}

			case testcase.expired == true:
				if err3 == nil {
					t.Errorf("Expecting non-nil error from ValidateJWT, instead %v", err3)
				}
				if id != uuid.Nil {
					t.Errorf("Expecting a nil uuid, instead got: %v", id)
				}
				if err1 != nil || err2 != nil {
					t.Errorf("Expecting no errors in making jwt, instead: %v, %v", err1, err2)
				}

			case testcase.outID == true:
				if uID != id {
					t.Errorf("Both ids should be equal.  Sent %v, recieved %v", uID, id)
				}
				if err1 != nil || err3 != nil {
					t.Errorf("Expected all nil errors, instead recieved: %v, %v, %v", err1, err2, err3)
				}

			}
		})
	}
}
