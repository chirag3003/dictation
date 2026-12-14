//go:build !windows

package windesktop

import "errors"

type stubRegStore struct{}

func newWin32RegStore() regStore                             { return stubRegStore{} }
func (stubRegStore) getString(string, string) (string, bool, error) { return "", false, nil }
func (stubRegStore) setString(string, string, string) error  { return errors.New("windesktop: only supported on windows") }
func (stubRegStore) deleteValue(string, string) error        { return nil }

