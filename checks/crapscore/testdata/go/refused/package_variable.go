package refused

import "os"

var debug = os.Getenv("DEBUG") == "1" || os.Getenv("TRACE") == "1"
