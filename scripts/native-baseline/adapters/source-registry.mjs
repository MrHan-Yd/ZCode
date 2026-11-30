import ts from "typescript";

function unwrap(node) {
  while (
    node &&
    (ts.isAsExpression(node) ||
      ts.isSatisfiesExpression(node) ||
      ts.isParenthesizedExpression(node))
  )
    node = node.expression;
  return node;
}

function literal(node) {
  node = unwrap(node);
  if (node && (ts.isStringLiteral(node) || ts.isNoSubstitutionTemplateLiteral(node)))
    return node.text;
  if (node?.kind === ts.SyntaxKind.TrueKeyword) return true;
  if (node?.kind === ts.SyntaxKind.FalseKeyword) return false;
  throw new Error("registry value must be a static literal");
}

function propertyName(node) {
  if (ts.isIdentifier(node) || ts.isStringLiteral(node) || ts.isNumericLiteral(node))
    return node.text;
  throw new Error("registry property must have a static name");
}

// Bugfix: 同名重复声明只取首个会漏掉其余成员，必须要求唯一匹配。
function namedDeclaration(source, symbol, predicate) {
  const matches = [];
  function visit(node) {
    if (predicate(node) && node.name?.getText(source) === symbol) matches.push(node);
    ts.forEachChild(node, visit);
  }
  visit(source);
  if (matches.length === 0) throw new Error(`registry symbol ${symbol} is missing`);
  if (matches.length > 1)
    throw new Error(
      `registry symbol ${symbol} is ambiguous: matched ${matches.length} declarations`,
    );
  return matches[0];
}

function arrayItems(node) {
  node = unwrap(node);
  if (node && ts.isArrayLiteralExpression(node)) {
    return node.elements.flatMap((element) =>
      ts.isSpreadElement(element) ? arrayItems(element.expression) : [unwrap(element)],
    );
  }
  if (node && ts.isConditionalExpression(node))
    return [...arrayItems(node.whenTrue), ...arrayItems(node.whenFalse)];
  throw new Error("registry must be a static array, including conditional branches");
}

function objectEntry(node, descriptor) {
  node = unwrap(node);
  if (!node || !ts.isObjectLiteralExpression(node))
    throw new Error("registry entry must be an object literal");
  const properties = new Map();
  for (const property of node.properties) {
    if (ts.isSpreadAssignment(property)) throw new Error("registry object spread is unsupported");
    if (!ts.isPropertyAssignment(property))
      throw new Error("registry entry property must be a static assignment");
    const name = propertyName(property.name);
    // Bugfix: 重复属性会被 Map 后者覆盖，必须显式拒绝而不是静默丢键。
    if (properties.has(name)) throw new Error(`registry entry property ${name} is duplicated`);
    properties.set(name, property.initializer);
  }
  const keyProperty = descriptor.property ?? "id";
  if (!properties.has(keyProperty))
    throw new Error(`registry entry is missing property ${keyProperty}`);
  const key = literal(properties.get(keyProperty));
  if (typeof key !== "string") throw new Error("registry key must be a string literal");
  const metadata = {};
  for (const field of descriptor.metadata ?? []) {
    if (!properties.has(field)) throw new Error(`registry entry is missing property ${field}`);
    metadata[field] = literal(properties.get(field));
  }
  return { key, metadata };
}

function objectKeys(initializer, symbol) {
  if (!initializer || !ts.isObjectLiteralExpression(initializer))
    throw new Error(`${symbol}: registry must be an object literal`);
  const seen = new Set();
  return initializer.properties.map((property) => {
    if (ts.isSpreadAssignment(property))
      throw new Error(`${symbol}: registry object spread is unsupported`);
    if (
      !ts.isPropertyAssignment(property) &&
      !ts.isShorthandPropertyAssignment(property) &&
      !ts.isMethodDeclaration(property)
    ) {
      throw new Error(`${symbol}: registry object property is unsupported`);
    }
    const key = propertyName(property.name);
    if (seen.has(key)) throw new Error(`${symbol}: registry object property ${key} is duplicated`);
    seen.add(key);
    return { key, metadata: {} };
  });
}

function typeEntries(source, node, descriptor) {
  if (ts.isUnionTypeNode(node))
    return node.types.flatMap((type) => typeEntries(source, type, descriptor));
  if (descriptor.kind === "type-union") {
    if (!ts.isLiteralTypeNode(node))
      throw new Error("type registry must contain only literal members");
    return [{ key: literal(node.literal), metadata: {} }];
  }
  if (!ts.isTypeReferenceNode(node))
    throw new Error("discriminated union must reference local interfaces");
  const name = node.typeName.getText(source);
  const declaration = namedDeclaration(source, name, ts.isInterfaceDeclaration);
  const property = descriptor.property ?? "type";
  const members = declaration.members.filter(
    (item) => ts.isPropertySignature(item) && propertyName(item.name) === property,
  );
  // Bugfix: 重复 discriminant 属性用 find 只取首项会 fail-open，必须要求唯一。
  if (members.length === 0) throw new Error(`${name}: discriminant ${property} is missing`);
  if (members.length > 1) throw new Error(`${name}: discriminant ${property} is duplicated`);
  const member = members[0];
  if (!member.type || !ts.isLiteralTypeNode(member.type))
    throw new Error(`${name}: discriminant must be a literal`);
  return [{ key: literal(member.type.literal), metadata: {} }];
}

function isFunctionLike(node) {
  return (
    ts.isFunctionDeclaration(node) ||
    ts.isFunctionExpression(node) ||
    ts.isArrowFunction(node) ||
    ts.isMethodDeclaration(node) ||
    ts.isConstructorDeclaration(node) ||
    ts.isGetAccessorDeclaration(node) ||
    ts.isSetAccessorDeclaration(node)
  );
}

function containsIdentifier(node, name) {
  let found = false;
  function visit(current) {
    if (found) return;
    if (ts.isIdentifier(current) && current.text === name) {
      found = true;
      return;
    }
    ts.forEachChild(current, visit);
  }
  visit(node);
  return found;
}

function walkFunctionScope(fn, callback) {
  function visit(node) {
    callback(node);
    if (isFunctionLike(node)) return;
    ts.forEachChild(node, visit);
  }
  ts.forEachChild(fn.body, visit);
}

function pushEntry(call, descriptor) {
  if (call.arguments.length !== 1)
    throw new Error(`${descriptor.symbol}: registry push must take one object literal`);
  const argument = unwrap(call.arguments[0]);
  if (!argument || !ts.isObjectLiteralExpression(argument))
    throw new Error(`${descriptor.symbol}: registry push must take one object literal`);
  return objectEntry(argument, descriptor);
}

// Bugfix: 原实现扫描函数内全部对象字面量，会把无关数组当成注册表，并漏掉 return [...BASE] 一类外部表。
// 这里只接受「函数内声明的表变量 + 对该变量的静态 push + 返回该变量」这一确定的静态形态。
function functionEntries(fn, descriptor) {
  if (!fn.body) throw new Error(`${descriptor.symbol}: registry function body is missing`);
  const returns = [];
  walkFunctionScope(fn, (node) => {
    if (ts.isReturnStatement(node)) returns.push(node);
  });
  if (returns.length !== 1)
    throw new Error(`${descriptor.symbol}: registry function must have exactly one return`);
  const returned = unwrap(returns[0].expression);
  let tracked;
  if (returned && ts.isIdentifier(returned)) {
    tracked = returned.text;
  } else if (
    returned &&
    ts.isCallExpression(returned) &&
    ts.isPropertyAccessExpression(returned.expression) &&
    returned.expression.name.text === "filter" &&
    ts.isIdentifier(returned.expression.expression)
  ) {
    tracked = returned.expression.expression.text;
  } else {
    throw new Error(`${descriptor.symbol}: registry function must return the registry table`);
  }
  const declarations = [];
  walkFunctionScope(fn, (node) => {
    if (ts.isVariableDeclaration(node) && ts.isIdentifier(node.name) && node.name.text === tracked)
      declarations.push(node);
  });
  if (declarations.length === 0)
    throw new Error(
      `${descriptor.symbol}: registry table ${tracked} is not declared in the function`,
    );
  if (declarations.length > 1)
    throw new Error(`${descriptor.symbol}: registry table ${tracked} is ambiguous`);
  const entries = arrayItems(declarations[0].initializer).map((item) =>
    objectEntry(item, descriptor),
  );
  const pushes = [];
  walkFunctionScope(fn, (node) => {
    if (isFunctionLike(node)) {
      if (containsIdentifier(node, tracked))
        throw new Error(
          `${descriptor.symbol}: registry table ${tracked} is captured by a nested function`,
        );
      return;
    }
    if (!ts.isIdentifier(node) || node.text !== tracked) return;
    const parent = node.parent;
    if (ts.isVariableDeclaration(parent) && parent.name === node) return;
    if (ts.isReturnStatement(parent) && parent.expression === node) return;
    if (ts.isPropertyAccessExpression(parent) && parent.expression === node) {
      const call = parent.parent;
      if (ts.isCallExpression(call) && call.expression === parent) {
        if (parent.name.text === "push") {
          pushes.push(pushEntry(call, descriptor));
          return;
        }
        if (
          parent.name.text === "filter" &&
          ts.isReturnStatement(call.parent) &&
          call.parent.expression === call
        )
          return;
      }
    }
    throw new Error(`${descriptor.symbol}: unsupported use of registry table ${tracked}`);
  });
  return [...entries, ...pushes];
}

export function extractRegistry(file, text, descriptor) {
  const source = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true);
  if (source.parseDiagnostics.length > 0) throw new Error(`${file}: TypeScript parse failed`);
  const { kind, symbol } = descriptor;
  if (kind === "type-union" || kind === "discriminated-union") {
    return typeEntries(
      source,
      namedDeclaration(source, symbol, ts.isTypeAliasDeclaration).type,
      descriptor,
    );
  }
  if (kind === "function-property") {
    return functionEntries(namedDeclaration(source, symbol, ts.isFunctionDeclaration), descriptor);
  }
  const variable = namedDeclaration(source, symbol, ts.isVariableDeclaration);
  const initializer = unwrap(variable.initializer);
  if (kind === "array-property")
    return arrayItems(initializer).map((item) => objectEntry(item, descriptor));
  if (kind === "array-values")
    return arrayItems(initializer).map((item) => ({ key: literal(item), metadata: {} }));
  if (kind === "object-keys") return objectKeys(initializer, symbol);
  if (kind === "enum-call") {
    if (
      !initializer ||
      !ts.isCallExpression(initializer) ||
      !ts.isPropertyAccessExpression(initializer.expression) ||
      initializer.expression.name.text !== "enum"
    )
      throw new Error(`${symbol}: registry must be an enum call`);
    return arrayItems(initializer.arguments[0]).map((item) => ({
      key: literal(item),
      metadata: {},
    }));
  }
  if (kind === "set-values") {
    if (
      !initializer ||
      !ts.isNewExpression(initializer) ||
      initializer.expression.getText(source) !== "Set"
    )
      throw new Error(`${symbol}: registry must be a literal Set`);
    return arrayItems(initializer.arguments?.[0]).map((item) => ({
      key: literal(item),
      metadata: {},
    }));
  }
  throw new Error(`unsupported registry kind ${kind}`);
}
