package main

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

func main() {
	godotenv.Load()

	key := os.Getenv("TEST_KEY")

	fmt.Printf(key)
}
