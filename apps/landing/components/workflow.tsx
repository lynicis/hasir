import { FileCode2, GitBranch, GitCommitHorizontal } from "lucide-react"

import { LanguagesSection } from "./language"

export function WorkflowSection() {
  return (
    <section className="wrap" id="workflow" aria-label="From schema to client">
      <div className="example">
        <div className="push">
          <h2>
            <span>$</span> git push origin main
          </h2>
          <span className="branch">
            <GitBranch /> main
          </span>
          <span>
            <GitCommitHorizontal /> a3f9c1e
          </span>
        </div>
        <div className="panes">
          <div className="source">
            <h3 className="file">
              <FileCode2 /> user.proto
            </h3>
            <pre>
              <code>
                <b>syntax</b> = <em>{'"proto3"'}</em>;{"\n\n"}
                <b>service</b> <i>UserService</i> {"{\n  "}
                <b>rpc</b> GetUser(<i>GetUserRequest</i>) <b>returns</b> (
                <i>User</i>);{"\n}\n\n"}
                <b>message</b> <i>GetUserRequest</i> {"{\n  "}
                <b>string</b> id = <em>1</em>;{"\n}\n\n"}
                <b>message</b> <i>User</i> {"{\n  "}
                <b>string</b> name = <em>1</em>;{"\n}"}
              </code>
            </pre>
          </div>
          <LanguagesSection />
        </div>
      </div>
    </section>
  )
}
