// Package insecure is what the rules of internal/safety/rules/own/go.yaml are tried on: each line that a rule has to
// find says so at its end, and nothing else may be found. It is never built.
package insecure

func sql(db *sql.DB, table, name string, id int) {
	db.Query(fmt.Sprintf("SELECT * FROM people WHERE name = '%s'", name))             // finds: go-sql-with-a-value-in-it
	db.ExecContext(ctx, fmt.Sprintf("insert into people values ('%s', %d)", name, 1)) // finds: go-sql-with-a-value-in-it
	db.Query("SELECT * FROM people WHERE name = '" + name + "'")                      // finds: go-sql-joined-with-a-value
	db.Exec("DELETE FROM people WHERE id = " + id)                                    // finds: go-sql-joined-with-a-value

	line := fmt.Sprintf("SELECT * FROM people WHERE name = '%s'", name)
	db.QueryRow(line) // finds: go-sql-with-a-value-in-it

	db.Query("SELECT * FROM people WHERE name = $1", name)
	db.Query(fmt.Sprintf("SELECT * FROM %s WHERE name = $1", table), name)
	db.Query("SELECT * FROM people"+" WHERE name = $1", name)
	db.Query("SELECT * FROM people WHERE name = $1 "+order, name)
	log.Printf("select what you want = %s", name)
}

func shell(name string) {
	exec.Command("sh", "-c", "ls "+name)                               // finds: go-shell-with-a-value-in-it
	exec.CommandContext(ctx, "bash", "-c", fmt.Sprintf("ls %s", name)) // finds: go-shell-with-a-value-in-it

	exec.Command("ls", name)
	exec.Command("sh", "-c", "ls | wc -l")
	exec.Command("sh", "-c", "ls "+"| wc -l")
	exec.Command("git", "log", "--format="+name)
}

func certificates(pool *x509.CertPool) {
	_ = &tls.Config{InsecureSkipVerify: true}                  // finds: go-believes-any-certificate
	_ = &tls.Config{ServerName: "a", InsecureSkipVerify: true} // finds: go-believes-any-certificate
	c.InsecureSkipVerify = true                                // finds: go-believes-any-certificate

	_ = &tls.Config{RootCAs: pool}
	_ = &tls.Config{InsecureSkipVerify: true, VerifyConnection: ownCheck}
	_ = &tls.Config{InsecureSkipVerify: false}
}

func files(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	os.ReadFile("/srv/files/" + name)                // finds: go-file-chosen-by-a-request
	os.Open(filepath.Join(dir, r.FormValue("file"))) // finds: go-file-chosen-by-a-request

	os.ReadFile(filepath.Join(dir, filepath.Base(name)))
	os.ReadFile("/srv/files/list")
	root.Open(name)
	os.Open(books.FileOf(r.PathValue("id")))
}

func local(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !filepath.IsLocal(name) {
		return
	}
	os.ReadFile(filepath.Join(dir, name))
}

func guarded(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/api/")
	if name == "" || strings.Contains(name, "/") {
		return
	}
	at := filepath.Join(dir, name+".json")
	os.ReadFile(at)
}

func passwords(password string, u user, file []byte) {
	sha256.Sum256([]byte(password))   // finds: go-password-with-a-fast-hash
	md5.Sum([]byte(u.Password))       // finds: go-password-with-a-fast-hash
	sha1.Sum([]byte(salt + password)) // finds: go-password-with-a-fast-hash

	sha256.Sum256(file)
	sha256.Sum256([]byte(token))
	bcrypt.GenerateFromPassword([]byte(password), 12)
}

func tokens(token string) {
	jwt.Parse(token, func(*jwt.Token) (any, error) { return jwt.UnsafeAllowNoneSignatureType, nil }) // finds: go-token-without-a-signature
	jwt.Parse(token, func(*jwt.Token) (any, error) { return key, nil }, jwt.WithValidMethods([]string{"ES256"}))
}
