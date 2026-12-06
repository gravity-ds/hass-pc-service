package platform

func NetworkInfoSupported() bool { return false }

func GetNetworkInfo() (*NetworkInfo, bool) { return nil, false }
