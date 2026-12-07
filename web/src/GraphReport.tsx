import { useEffect, useState } from "react";
import type { JSX } from "react";
import { errorMessage, getGraphReport } from "./api";
import { formatTime } from "./format";
import { topicId } from "./graphStyle";
import type { GraphReport as Report } from "./types";

type GraphReportProps = {
  onSelect: (id: string) => void;
};

type SelectButtonProps = {
  id: string;
  label: string;
  onSelect: (id: string) => void;
};

const SelectButton = ({ id, label, onSelect }: SelectButtonProps): JSX.Element => (
  <button
    type="button"
    className="link-button"
    onClick={() => {
      onSelect(id);
    }}
  >
    {label}
  </button>
);

const projectLabel = (project: string): string =>
  project === "" ? "global" : project;

export const GraphReport = ({ onSelect }: GraphReportProps): JSX.Element => {
  const [report, setReport] = useState<Report | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    const load = async (): Promise<void> => {
      try {
        setReport(await getGraphReport(controller.signal));
      } catch (loadError: unknown) {
        if (!controller.signal.aborted) {
          setError(errorMessage(loadError));
        }
      }
    };
    void load();
    return () => {
      controller.abort();
    };
  }, []);

  if (error !== null) {
    return (
      <p className="error-text" role="alert">
        {error}
      </p>
    );
  }
  if (report === null) {
    return <p className="hint">Loading…</p>;
  }

  const { counts } = report;

  return (
    <div className="stack">
      <small>Generated {formatTime(report.generated_at)}</small>
      <dl className="facts" aria-label="Counts">
        <div className="fact">
          <dt>Nodes</dt>
          <dd>{counts.nodes}</dd>
        </div>
        <div className="fact">
          <dt>Edges</dt>
          <dd>{counts.edges}</dd>
        </div>
        <div className="fact">
          <dt>Broken links</dt>
          <dd>{counts.broken_links}</dd>
        </div>
        <div className="fact">
          <dt>Orphans</dt>
          <dd>{counts.orphans}</dd>
        </div>
        <div className="fact">
          <dt>Unindexed</dt>
          <dd>{counts.unindexed}</dd>
        </div>
        <div className="fact">
          <dt>Dangling</dt>
          <dd>{counts.dangling}</dd>
        </div>
        <div className="fact">
          <dt>Promotion candidates</dt>
          <dd>{counts.promotion}</dd>
        </div>
        <div className="fact">
          <dt>Forget candidates</dt>
          <dd>{counts.forget_candidates}</dd>
        </div>
        <div className="fact">
          <dt>Topics</dt>
          <dd>{counts.topics}</dd>
        </div>
        <div className="fact">
          <dt>Without a topic</dt>
          <dd>{counts.untopiced}</dd>
        </div>
        <div className="fact">
          <dt>Root topics</dt>
          <dd>{counts.roots}</dd>
        </div>
        <div className="fact">
          <dt>Max depth</dt>
          <dd>{counts.max_depth}</dd>
        </div>
      </dl>

      <h3>Topics</h3>
      {report.topics.length === 0 ? (
        <p className="hint">No topics.</p>
      ) : (
        <div className="table-scroll">
          <table aria-label="Topics">
            <thead>
              <tr>
                <th scope="col">Topic</th>
                <th scope="col">Own entries</th>
                <th scope="col">Entries beneath</th>
                <th scope="col">Description</th>
              </tr>
            </thead>
            <tbody>
              {report.topics.map((topic) => (
                <tr key={topic.slug}>
                  <td style={{ paddingLeft: `${String(1.25 * topic.depth)}rem` }}>
                    <SelectButton id={topicId(topic.slug)} label={topic.slug} onSelect={onSelect} />
                  </td>
                  <td>{topic.members}</td>
                  <td>{topic.total}</td>
                  <td>{topic.description}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      <h3>Without a topic</h3>
      {report.untopiced.length === 0 ? (
        <p className="hint">Every entry has a topic.</p>
      ) : (
        <div className="table-scroll">
          <table aria-label="Without a topic">
            <thead>
              <tr>
                <th scope="col">Project</th>
                <th scope="col">Entries</th>
              </tr>
            </thead>
            <tbody>
              {report.untopiced.map((row) => (
                <tr key={row.project}>
                  <td>{projectLabel(row.project)}</td>
                  <td>{row.count}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      <h3>Hubs</h3>
      {report.hubs.length === 0 ? (
        <p className="hint">No hubs.</p>
      ) : (
        <div className="table-scroll">
          <table aria-label="Hubs">
            <thead>
              <tr>
                <th scope="col">Node</th>
                <th scope="col">Project</th>
                <th scope="col">In-degree</th>
                <th scope="col">Linking projects</th>
                <th scope="col">Promotion</th>
              </tr>
            </thead>
            <tbody>
              {report.hubs.map((hub) => (
                <tr key={hub.id}>
                  <td>
                    <SelectButton id={hub.id} label={hub.name} onSelect={onSelect} />
                  </td>
                  <td>{projectLabel(hub.project)}</td>
                  <td>{hub.in_degree}</td>
                  <td>{hub.linking_projects}</td>
                  <td>{hub.promotion_candidate && <span className="badge">promote</span>}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      <h3>Orphans</h3>
      {report.orphans.length === 0 ? (
        <p className="hint">No orphans.</p>
      ) : (
        <div className="table-scroll">
          <table aria-label="Orphans">
            <thead>
              <tr>
                <th scope="col">Node</th>
                <th scope="col">Project</th>
                <th scope="col">Kind</th>
              </tr>
            </thead>
            <tbody>
              {report.orphans.map((orphan) => (
                <tr key={orphan.id}>
                  <td>
                    <SelectButton id={orphan.id} label={orphan.name} onSelect={onSelect} />
                  </td>
                  <td>{projectLabel(orphan.project)}</td>
                  <td>{orphan.kind}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      <h3>Forget candidates</h3>
      <p className="hint">
        {report.usage_since === undefined
          ? "No usage data yet"
          : `Usage data since ${report.usage_since}`}
      </p>
      {report.forget_candidates.length === 0 ? (
        <p className="hint">No forget candidates.</p>
      ) : (
        <div className="table-scroll">
          <table aria-label="Forget candidates">
            <thead>
              <tr>
                <th scope="col">Node</th>
                <th scope="col">Project</th>
                <th scope="col">Kind</th>
              </tr>
            </thead>
            <tbody>
              {report.forget_candidates.map((candidate) => (
                <tr key={candidate.id}>
                  <td>
                    <SelectButton id={candidate.id} label={candidate.name} onSelect={onSelect} />
                  </td>
                  <td>{projectLabel(candidate.project)}</td>
                  <td>{candidate.kind}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      <h3>Broken links</h3>
      {report.broken_links.length === 0 ? (
        <p className="hint">No broken links.</p>
      ) : (
        <div className="table-scroll">
          <table aria-label="Broken links">
            <thead>
              <tr>
                <th scope="col">Source</th>
                <th scope="col">Missing target</th>
              </tr>
            </thead>
            <tbody>
              {report.broken_links.map((link) => (
                <tr key={`${link.source}|${link.target}`}>
                  <td>
                    <SelectButton id={link.source} label={link.source} onSelect={onSelect} />
                  </td>
                  <td>
                    <code>{link.target}</code>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      <h3>Index gaps</h3>
      {report.index_gaps.length === 0 ? (
        <p className="hint">No index gaps.</p>
      ) : (
        <div className="table-scroll">
          <table aria-label="Index gaps">
            <thead>
              <tr>
                <th scope="col">Project</th>
                <th scope="col">Gap</th>
                <th scope="col">Path</th>
              </tr>
            </thead>
            <tbody>
              {report.index_gaps.map((gap) => (
                <tr key={`${gap.project}|${gap.kind}|${gap.path}`}>
                  <td>{projectLabel(gap.project)}</td>
                  <td>{gap.kind}</td>
                  <td>
                    {gap.kind === "unindexed" ? (
                      <SelectButton id={gap.path} label={gap.path} onSelect={onSelect} />
                    ) : (
                      <code>{gap.path}</code>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
};
