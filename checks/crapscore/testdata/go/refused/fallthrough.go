package refused

func steps(n int) int {
	sum := 0
	switch n {
	case 1:
		sum++
		fallthrough
	case 2:
		sum++
	}
	return sum
}
