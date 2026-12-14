import { useLayoutEffect, useRef } from "react";
import { useHost, type Brand, type Choice, type Group } from "./host";

export function Icon({ name, size = 14 }: { name: string; size?: number }) {
  const node = useRef<SVGSVGElement>(null);
  const { hydrate } = useHost();
  useLayoutEffect(() => {
    if (node.current?.parentElement) hydrate(node.current.parentElement);
  }, [name, hydrate]);
  return (
    <svg
      ref={node}
      key={name}
      className={"agent-icon harness-icon" + (name === "arc-spinner" ? " credential-spin" : "")}
      data-icon={name}
      width={size}
      height={size}
      aria-hidden="true"
      focusable="false"
    />
  );
}
const filename = (logo?: string) => (logo && !logo.endsWith(".png") ? logo + ".svg" : logo);
export function Logo({ brand }: { brand: Brand }) {
  return (
    <span className={"credential-logo" + (brand.monochrome ? " monochrome" : "")}>
      {brand.icon ? (
        <Icon name={brand.icon} size={18} />
      ) : (
        <img src={"/images/credentials/" + filename(brand.logo)} alt="" />
      )}
    </span>
  );
}
// The surrounding app owns the floating menu, keyboard controls and focus.
// React owns the options and selection, including dependent model/effort fields.
type Props = {
  options: Choice[];
  value: string;
  change: (value: string) => void;
  label: string;
  name?: string;
  group?: Group;
  id?: string;
  hint?: string;
  disabled?: boolean;
};
export function Selector({ options, value, change, label, name, group, id, hint, disabled }: Props) {
  const { enhance } = useHost();
  const ref = useRef<HTMLSelectElement>(null);
  const menu = useRef<ReturnType<typeof enhance>>(undefined);
  useLayoutEffect(() => {
    const control = enhance(ref.current!);
    if (!control) return;
    menu.current = control;
    if (group) {
      control.trigger.classList.add("credential-add-trigger");
      control.panel.classList.add("credential-add-panel");
    } else {
      control.panel.classList.add("credential-default-panel");
      const value = control.trigger.querySelector(".hui-select-value");
      if (value) {
        value.id = id + "-value";
        control.trigger.setAttribute("aria-labelledby", id + "-label " + value.id);
      }
      if (hint) control.trigger.setAttribute("aria-describedby", id + "-hint");
    }
    return () => {
      menu.current = undefined;
      control.destroy();
    };
  }, [id, group, enhance, hint, label]);
  useLayoutEffect(() => menu.current?.refresh());
  return (
    <select
      ref={ref}
      name={name}
      id={id}
      disabled={disabled}
      className={"select " + (group ? "credential-add-menu" : "credential-default-select")}
      data-credential-add-menu={group}
      data-icon={group ? "plus" : undefined}
      data-align={group ? undefined : "end"}
      data-min-width={name === "model" ? 280 : 216}
      data-reveal-selected={group ? undefined : ""}
      aria-label={group ? label : undefined}
      aria-describedby={hint ? id + "-hint" : undefined}
      value={value}
      onChange={(e) => {
        const option = e.currentTarget.value;
        if (group) {
          e.currentTarget.options[0].selected = true;
          menu.current?.refresh();
          e.currentTarget.focus();
        }
        change(option);
      }}
    >
      {group && (
        <option value="" disabled hidden>
          {label}
        </option>
      )}
      {options.map((o) => (
        <option
          key={o.id}
          value={o.id}
          data-brand={filename(o.logo)}
          data-brand-monochrome={o.monochrome ? "" : undefined}
          data-option-icon={o.icon}
          data-i18n-skip={name === "model" ? "" : undefined}
        >
          {o.name}
        </option>
      ))}
    </select>
  );
}
