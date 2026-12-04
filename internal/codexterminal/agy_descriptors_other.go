//go:build !darwin && !linux

package codexterminal

import "context"

func readAgyDescriptors(context.Context, int, string) agyDescriptors { return agyDescriptors{} }
