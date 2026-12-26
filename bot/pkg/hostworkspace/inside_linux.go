package hostworkspace

func systemMountPoints() ([]string, error) {
	all, err := mounts("/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	points := make([]string, 0, len(all))
	for _, m := range all {
		points = append(points, m.at)
	}

	return points, nil
}
