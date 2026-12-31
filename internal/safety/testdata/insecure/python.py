# What the rules of internal/safety/rules/own/python.yaml are tried on, see go.go beside it. It is never run.
import hashlib
import marshal
import os
import pickle
import ssl
import subprocess

import httpx
import requests
import yaml
from flask import Flask, render_template_string, request, send_file

app = Flask(__name__)


def code(text):
    eval(text)  # finds: py-runs-text-as-code
    exec(text, {})  # finds: py-runs-text-as-code

    eval("1 + 1")
    model.eval()
    cursor.exec(text)


def shell(name):
    subprocess.run(f"ls {name}", shell=True)  # finds: py-shell-with-a-value-in-it
    subprocess.call("ls " + name, shell=True)  # finds: py-shell-with-a-value-in-it
    os.system("ls %s" % name)  # finds: py-shell-with-a-value-in-it

    subprocess.run(["ls", name])
    subprocess.run("ls | wc -l", shell=True)
    os.system("ls")


def sql(cursor, name, table):
    cursor.execute(f"SELECT * FROM people WHERE name = '{name}'")  # finds: py-sql-with-a-value-in-it
    cursor.execute("SELECT * FROM people WHERE name = '%s'" % name)  # finds: py-sql-with-a-value-in-it
    cursor.execute("SELECT * FROM people WHERE name = '" + name + "'")  # finds: py-sql-with-a-value-in-it
    cursor.execute("INSERT INTO people VALUES ('{}')".format(name))  # finds: py-sql-with-a-value-in-it

    cursor.execute("SELECT * FROM people WHERE name = %s", (name,))
    cursor.execute(f"SELECT * FROM {table} WHERE name = %s", (name,))
    cursor.execute("SELECT * FROM {} WHERE name = %s".format(table), (name,))
    cursor.execute("SELECT * FROM people WHERE name = %(name)s", {"name": name})


def objects(data):
    pickle.loads(data)  # finds: py-opens-an-object-of-somebody
    marshal.loads(data)  # finds: py-opens-an-object-of-somebody
    yaml.load(data)  # finds: py-opens-an-object-of-somebody
    yaml.load(data, Loader=yaml.UnsafeLoader)  # finds: py-opens-an-object-of-somebody

    yaml.safe_load(data)
    yaml.load(data, Loader=yaml.SafeLoader)
    pickle.loads(pickle.dumps(data))
    json.loads(data)


def certificates(url, session):
    requests.get(url, verify=False)  # finds: py-believes-any-certificate
    httpx.post(url, json={}, verify=False)  # finds: py-believes-any-certificate
    session.verify = False  # finds: py-believes-any-certificate
    ssl._create_unverified_context()  # finds: py-believes-any-certificate

    requests.get(url, verify="ca.pem")
    requests.get(url)


@app.route("/")
def page(name):
    render_template_string(f"<h1>{name}</h1>")  # finds: py-template-made-of-a-value
    return render_template_string("<h1>{{ name }}</h1>", name=name)


@app.route("/file")
def files():
    name = request.args.get("name")
    open("/srv/files/" + name)  # finds: py-file-or-address-chosen-by-a-request
    send_file(name)  # finds: py-file-or-address-chosen-by-a-request
    requests.get(request.args["address"])  # finds: py-file-or-address-chosen-by-a-request

    open("/srv/files/" + os.path.basename(name))
    open("/srv/files/list")
    requests.get("https://example.org/people", params={"name": name})


def passwords(password, user, file):
    hashlib.sha256(password.encode())  # finds: py-password-with-a-fast-hash
    hashlib.md5(user.password.encode("utf-8"))  # finds: py-password-with-a-fast-hash

    hashlib.sha256(file)
    hashlib.scrypt(password.encode(), salt=b"1", n=2, r=8, p=1)


app.run(host="0.0.0.0", debug=True)  # finds: py-debugger-open-to-the-network
app.run(host="0.0.0.0")
app.run(debug=True)
