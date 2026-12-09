package templates

type RegisterFormData struct {
	Nombre       string
	Apellido     string
	Email        string
	NroDocumento string
	Institucion  string
	Message      string
	Errors       map[string]string
}

type LoginFormData struct {
	Email   string
	Message string
}

type RecoveryFormData struct {
	Email   string
	Message string
	IsError bool
}

type ResetPasswordFormData struct {
	Message string
	IsError bool
}

func inputClass(invalid bool) string {
	class := "mt-1 w-full rounded-md border px-3 py-2 "
	if invalid {
		return class + "border-red-500 focus:border-red-500 focus:ring-red-500"
	}
	return class + "border-slate-300"
}
