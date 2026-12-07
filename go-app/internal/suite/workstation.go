package suite

import (
	"bytes"
	"context"
	"fmt"
)

const workstationStyle = `{
  FTitleBack = (solid, "#2a2d32");
  FTitleColor = "#ffcb2e";
  UTitleBack = (solid, "#1b1d20");
  UTitleColor = "#d4d4d4";
  MenuTitleBack = (solid, "#2a2d32");
  MenuTitleColor = "#ffcb2e";
  MenuTextBack = (solid, "#1b1d20");
  MenuTextColor = "#f0f0f0";
  IconBack = (solid, "#30343a");
}
`

func (s Service) workstationTemplate(ctx context.Context) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return []byte(workstationStyle), nil
}

func validateWindowMaker(ctx context.Context, body []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(body) == 0 || len(body) > 16*1024 || !bytes.Equal(body, []byte(workstationStyle)) {
		return fmt.Errorf("arquivo de estilo Window Maker não corresponde ao preset nativo")
	}
	return nil
}
