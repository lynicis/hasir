"use client"

import { useState } from "react"

import { CopyCommand } from "./copy-command"

const outputs = ["TypeScript", "Go", "JavaScript", "API docs"] as const
const path = "sdk/acme/users/a3f9c1e"

export function LanguagesSection() {
  const [output, setOutput] = useState<(typeof outputs)[number]>("TypeScript")
  const install =
    output === "Go"
      ? `go get api.hasir.example.com/${path}/go-connectrpc`
      : `npm install git+ssh://git@hasir.example.com:2222/${path}/js-connectrpc/`

  return (
    <div id="languages">
      <div className="choices" role="group" aria-label="Generated output">
        {outputs.map((name) => (
          <button
            type="button"
            key={name}
            aria-pressed={name === output}
            onClick={() => setOutput(name)}
          >
            {name}
          </button>
        ))}
      </div>
      {output === "API docs" ? (
        <div className="api-docs">
          <h3>UserService.GetUser</h3>
          <p>
            Request <code>GetUserRequest</code>
          </p>
          <p>
            <code>id</code> — string, field 1
          </p>
          <p>
            Response <code>User</code>
          </p>
          <p>
            <code>name</code> — string, field 1
          </p>
        </div>
      ) : (
        <>
          {output === "Go" ? (
            <pre>
              <code>
                client := usersconnect.<i>NewUserServiceClient</i>({"\n  "}
                http.DefaultClient, <em>{'"https://api.example.com"'}</em>,
                {"\n)\n\n"}
                res, err := client.<i>GetUser</i>(ctx, connect.NewRequest(
                {"\n  "}
                &amp;users.GetUserRequest{"{Id: "}
                <em>{'"42"'}</em>
                {"},\n))"}
              </code>
            </pre>
          ) : (
            <pre>
              <code>
                <b>import</b> {"{ createClient }"} <b>from</b>{" "}
                <em>{'"@connectrpc/connect"'}</em>;{"\n"}
                <b>import</b> {"{ UserService }"} <b>from</b>{" "}
                <em>{'"./user_pb.js"'}</em>;{"\n\n"}
                <b>const</b> client = <i>createClient</i>(UserService,
                transport);{"\n\n"}
                <b>const</b> user = <b>await</b> client.<i>getUser</i>(
                {"{ id: "}
                <em>{'"42"'}</em>
                {" });\n"}
                {output === "TypeScript" ? (
                  <>
                    <b>const</b> name: <i>string</i> = user.name;
                  </>
                ) : (
                  <>console.log(user.name);</>
                )}
              </code>
            </pre>
          )}
          <CopyCommand key={output} label="install command" command={install} />
        </>
      )}
    </div>
  )
}
