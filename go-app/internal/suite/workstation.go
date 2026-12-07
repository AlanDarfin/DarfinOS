package suite

import (
	"context"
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

