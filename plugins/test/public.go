package test

import (
	"fmt"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func publicFontPath(name string) (string, error) {
	values, err := rosm.CallFunc("public.font.get", []string{name})
	if err != nil {
		return "", err
	}
	if len(values) != 1 {
		return "", fmt.Errorf("invalid font result")
	}
	path, ok := values[0].(string)
	if !ok {
		return "", fmt.Errorf("invalid font path")
	}
	return path, nil
}

func publicImage(name, text, font string) ([]byte, error) {
	values, err := rosm.CallFunc(name, []string{text, font})
	if err != nil {
		return nil, err
	}
	if len(values) != 1 {
		return nil, fmt.Errorf("invalid image result")
	}
	pic, ok := values[0].([]byte)
	if !ok {
		return nil, fmt.Errorf("invalid image data")
	}
	return pic, nil
}
