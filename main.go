// Команда expense-tracker — веб-приложение «Учёт личных трат».
//
// Этот файл нужен, чтобы проект запускался командой `go run .` из корня.
// То же самое делает cmd/server; вся сборка приложения находится в internal/app.
package main

import "expense-tracker/internal/app"

func main() { app.Main() }
