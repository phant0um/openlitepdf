package cache

import (
	"errors"
	"io/fs"
	"syscall"
)

// Status é o retrato do cache sem criar nem alterar nada. O doctor usa para mostrar o estado
// (AC7.1, AC7.2) sem reimplementar a regra: a decisão de segurança continua em validar.
type Status struct {
	Path string
	// Exists é false quando a pasta ainda não foi criada. WHY não vira problema: a pasta nasce
	// no primeiro render (AC7.3), e o doctor não cria nada (AC7.5).
	Exists bool
	// Perm e Owner são o que o lstat mostrou. Servem para o doctor escolher o conserto: chmod
	// resolve permissão, mas dono alheio só se resolve apagando a pasta.
	Perm  uint32
	Owner uint32
	// Problem é a causa de validar, vazia quando o cache é seguro.
	Problem string
}

// Inspect lê o estado do cache sem tocar nele. WHY lstat e não Stat: a mesma regra de validar,
// para que um symlink no lugar da pasta apareça como problema e não seja seguido.
func Inspect(dir string) Status {
	st := Status{Path: dir}
	info, err := lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return st
	}
	if err != nil {
		st.Problem = err.Error()
		return st
	}
	st.Exists = true
	st.Perm = uint32(info.Mode().Perm())
	if sys, ok := info.Sys().(*syscall.Stat_t); ok {
		st.Owner = sys.Uid
	}
	if verr := validar(dir); verr != nil {
		st.Problem = verr.Error()
	}
	return st
}
